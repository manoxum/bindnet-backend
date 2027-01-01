// Package linkrules guarda a senha e o prazo dos links de ficheiros e pastas, e
// decide quem pode abrir cada um. As regras vao pelo token do link: valem para
// os ficheiros guardados, as partilhas do browser e as da pasta do servidor, e
// continuam a valer depois de o backend reiniciar.
package linkrules

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Rule e o que o dono pediu para um link. Sem regra, abre a qualquer um que o tenha.
type Rule struct {
	hash    string
	Expires *time.Time
}

func (r Rule) Locked() bool { return r.hash != "" }

func (r Rule) Expired() bool { return r.Expires != nil && !time.Now().Before(*r.Expires) }

// Change e o que muda; nil deixa como esta.
type Change struct {
	// Password vazia retira a senha.
	Password *string `json:"password"`
	// Hours 0 retira o prazo.
	Hours *int `json:"hours"`
}

const maxHours = 24 * 365

var errPassword = errors.New("a senha tem de ter entre 6 e 72 caracteres")

// Rules le e muda as regras. Sem base de dados (testes) nenhum link tem regras.
type Rules struct {
	db    *sql.DB
	tries tries
}

func New(db *sql.DB) *Rules { return &Rules{db: db} }

// Of devolve a regra de um link.
func (s *Rules) Of(ctx context.Context, token string) (Rule, error) {
	var r Rule
	if s == nil || s.db == nil {
		return r, nil
	}
	err := s.db.QueryRowContext(ctx, `SELECT password_hash, expires_at FROM file_link_rules WHERE token = $1`, token).Scan(&r.hash, &r.Expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Rule{}, nil
	}
	return r, err
}

// All devolve todas, para as listas do dono.
func (s *Rules) All(ctx context.Context) (map[string]Rule, error) {
	all := map[string]Rule{}
	if s == nil || s.db == nil {
		return all, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT token, password_hash, expires_at FROM file_link_rules`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var token string
		var r Rule
		if err := rows.Scan(&token, &r.hash, &r.Expires); err != nil {
			return nil, err
		}
		all[token] = r
	}
	return all, rows.Err()
}

// Set muda a senha, o prazo ou os dois.
func (s *Rules) Set(ctx context.Context, token string, c Change) error {
	hash, expires := "", sql.NullTime{}
	if c.Password != nil && *c.Password != "" {
		if len([]rune(*c.Password)) < 6 || len(*c.Password) > 72 {
			return errPassword
		}
		made, err := bcrypt.GenerateFromPassword([]byte(*c.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		hash = string(made)
	}
	if c.Hours != nil && *c.Hours != 0 {
		if *c.Hours < 1 || *c.Hours > maxHours {
			return errors.New("o prazo tem de ficar entre 1 hora e 1 ano")
		}
		expires = sql.NullTime{Time: time.Now().Add(time.Duration(*c.Hours) * time.Hour), Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO file_link_rules (token, password_hash, expires_at) VALUES ($1, $2, $3)
		ON CONFLICT (token) DO UPDATE SET updated_at = now(),
			password_hash = CASE WHEN $4 THEN excluded.password_hash ELSE file_link_rules.password_hash END,
			expires_at = CASE WHEN $5 THEN excluded.expires_at ELSE file_link_rules.expires_at END`,
		token, hash, expires, c.Password != nil, c.Hours != nil)
	return err
}

// Forget apaga a regra de um link que deixou de existir.
func (s *Rules) Forget(ctx context.Context, token string) error {
	if s == nil || s.db == nil || token == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM file_link_rules WHERE token = $1`, token)
	return err
}
