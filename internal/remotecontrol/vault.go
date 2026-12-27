package remotecontrol

// Senhas centrais: criam-se a parte e ligam-se a um ou varios nos. Cada ligacao
// grava a chave derivada daquele no (a mesma conta de sempre, por isso quem pede
// nao muda). Para ligar mais nos depois, guarda-se a senha; a API nunca a devolve.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
)

// AccessPassword e uma senha central, sem o segredo.
type AccessPassword struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Screen bool     `json:"screen"`
	Nodes  []string `json:"nodes"`
	// O que tem: um PIN, uma senha, ou os dois.
	HasPIN      bool `json:"hasPin"`
	HasPassword bool `json:"hasPassword"`
}

// PasswordInput cria ou altera uma senha; Password e PIN vazios mantem os atuais.
type PasswordInput struct {
	Name     string   `json:"name"`
	Password string   `json:"password"`
	PIN      string   `json:"pin"`
	Screen   bool     `json:"screen"`
	Nodes    []string `json:"nodes"`
}

// ListPasswords lista as senhas com os nos ligados a cada uma.
func (s *Service) ListPasswords(ctx context.Context) ([]AccessPassword, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id::text, a.name, a.screen, a.pin <> '', a.secret <> '',
		COALESCE(string_agg(l.pairing_id::text, ','), '') FROM mesh_access_password a
		LEFT JOIN mesh_remote_password l ON l.password_id = a.id GROUP BY a.id ORDER BY a.name`)
	all := []AccessPassword{}
	if err != nil {
		return all, err
	}
	defer rows.Close()
	for rows.Next() {
		var p AccessPassword
		var nodes string
		if err := rows.Scan(&p.ID, &p.Name, &p.Screen, &p.HasPIN, &p.HasPassword, &nodes); err != nil {
			return all, err
		}
		p.Nodes = []string{}
		if nodes != "" {
			p.Nodes = strings.Split(nodes, ",")
		}
		all = append(all, p)
	}
	return all, rows.Err()
}

// SavePassword cria (id vazio) ou altera uma senha e refaz as suas ligacoes.
func (s *Service) SavePassword(ctx context.Context, id string, in PasswordInput) (AccessPassword, error) {
	out := AccessPassword{Name: strings.TrimSpace(in.Name), Screen: in.Screen, Nodes: []string{}}
	if out.Name == "" || utf8.RuneCountInString(out.Name) > 60 {
		return out, errors.New("dê um nome à senha (até 60 caracteres)")
	}
	size := utf8.RuneCountInString(in.Password)
	switch {
	case id == "" && in.Password == "" && in.PIN == "":
		return out, errors.New("escreva um PIN, uma senha, ou os dois")
	case in.Password != "" && (size < minPassword || size > maxPassword):
		return out, errors.New("a senha precisa de 8 a 128 caracteres")
	case in.PIN != "" && !validPIN(in.PIN):
		return out, errors.New("o PIN tem de ter 4 a 12 algarismos")
	}
	entries, err := s.load(ctx)
	if err != nil {
		return out, err
	}
	linked, err := passwords(ctx, s.db)
	if err != nil {
		return out, err
	}
	for _, node := range in.Nodes {
		if !slices.ContainsFunc(entries, func(e entry) bool { return e.pairing.ID == node }) {
			return out, pairing.ErrNotFound
		}
		waiting := slices.ContainsFunc(entries, func(e entry) bool { return e.pairing.ID == node && !e.pairing.Live(time.Now()) })
		if waiting && (id == "" || linked[node].id != id) {
			return out, errNotTrusted
		}
		if !slices.Contains(out.Nodes, node) {
			out.Nodes = append(out.Nodes, node)
		}
	}
	s.saving.Lock()
	defer s.saving.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()
	secret, pin := in.Password, in.PIN
	if id == "" {
		err = tx.QueryRowContext(ctx, `INSERT INTO mesh_access_password (name, secret, screen, pin) VALUES ($1, $2, $3, $4)
			RETURNING id::text`, out.Name, secret, out.Screen, pin).Scan(&out.ID)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE mesh_access_password SET name = $2, screen = $3,
			secret = COALESCE(NULLIF($4, ''), secret), pin = COALESCE(NULLIF($5, ''), pin) WHERE id::text = $1 RETURNING id::text, secret, pin`,
			id, out.Name, out.Screen, secret, pin).Scan(&out.ID, &secret, &pin)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return out, errors.New("esta senha já não existe")
	}
	if err != nil {
		return out, err
	}
	out.HasPIN, out.HasPassword = pin != "", secret != ""
	if _, err := tx.ExecContext(ctx, `DELETE FROM mesh_remote_password WHERE password_id::text = $1`, out.ID); err != nil {
		return out, err
	}
	for _, node := range out.Nodes {
		// Um no tem uma so senha: a ligacao nova substitui a que houvesse.
		if _, err := tx.ExecContext(ctx, `INSERT INTO mesh_remote_password (pairing_id, access_key, screen, password_id, pin_key)
			VALUES ($1::uuid, $2, $3, $4::uuid, $5) ON CONFLICT (pairing_id) DO UPDATE SET access_key = EXCLUDED.access_key,
			screen = EXCLUDED.screen, password_id = EXCLUDED.password_id, pin_key = EXCLUDED.pin_key, failures = 0, locked_until = NULL,
			updated_at = CURRENT_TIMESTAMP`, node, derived(secret, node), out.Screen, out.ID, derived(pin, node)); err != nil {
			return out, err
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	s.wake()
	return out, nil
}

// DeletePassword apaga a senha e, com ela, as suas ligacoes.
func (s *Service) DeletePassword(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM mesh_access_password WHERE id::text = $1`, id)
	s.wake()
	return err
}

// derived e o que se guarda por no; sem segredo, nada.
func derived(secret, node string) string {
	if secret == "" {
		return ""
	}
	return hex.EncodeToString(proof.Key(secret, node))
}
