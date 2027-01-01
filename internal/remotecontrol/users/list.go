// Package users guarda os utilizadores remotos deste computador: quem pode entrar com um PIN ou uma senha, de que
// nos, e com que acordo. Quem abre e encerra as sessoes e o pacote de cima.
package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"bindnet/backend/internal/remotecontrol/users/agreement"
)

// Como cada utilizador se relaciona com o acordo padrao.
const (
	FollowsStandard = "standard"
	OwnAgreement    = "own"
	fromBefore      = "legacy" // uma senha de antes; mostra-se como OwnAgreement
)

// Store le e grava os utilizadores. Quem chama garante uma alteracao de cada vez.
type Store struct{ db *sql.DB }

// New monta o acesso aos utilizadores.
func New(db *sql.DB) *Store { return &Store{db} }

// User e um utilizador remoto, sem os segredos.
type User struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// AnyNode: entra de qualquer no emparelhado; senao, so dos de Nodes.
	AnyNode     bool              `json:"anyNode"`
	Nodes       []string          `json:"nodes"`
	HasPIN      bool              `json:"hasPin"`
	HasPassword bool              `json:"hasPassword"`
	Agreement   string            `json:"agreement"`
	Own         agreement.Choices `json:"own"`
	SeenAt      *time.Time        `json:"seenAt,omitempty"`
	SeenNode    string            `json:"seenNode,omitempty"`
	Rights      agreement.Rights  `json:"-"`

	secret, pin string // so aqui dentro
	screen      bool
	stored      string // o acordo como esta na base
}

// Enters diz se este utilizador pode entrar a partir de um no.
func (u User) Enters(node string) bool {
	if !u.Enabled || !u.HasPIN && !u.HasPassword {
		return false
	}
	if u.AnyNode {
		return true
	}
	for _, one := range u.Nodes {
		if one == node {
			return true
		}
	}
	return false
}

// List devolve todos, pelo nome.
func (s *Store) List(ctx context.Context) ([]User, error) {
	if err := s.adopt(ctx); err != nil {
		return nil, err
	}
	standard, err := agreement.Standard(ctx, s.db)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id::text, a.name, a.enabled, a.any_node, a.agreement, a.own::text, a.screen, a.seen_at, a.seen_node,
		a.secret, a.pin, COALESCE(bool_or(n.access_key <> ''), false), COALESCE(bool_or(n.pin_key <> ''), false),
		COALESCE(string_agg(n.pairing_id::text, ',' ORDER BY n.pairing_id), '')
		FROM mesh_access_password a LEFT JOIN mesh_remote_user_node n ON n.user_id = a.id GROUP BY a.id ORDER BY lower(a.name), a.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []User{}
	for rows.Next() {
		u := User{Nodes: []string{}}
		var own, nodes string
		var keyed, pinned bool
		if err := rows.Scan(&u.ID, &u.Name, &u.Enabled, &u.AnyNode, &u.stored, &own, &u.screen, &u.SeenAt, &u.SeenNode,
			&u.secret, &u.pin, &keyed, &pinned, &nodes); err != nil {
			return nil, err
		}
		u.HasPassword, u.HasPIN = keyed || u.secret != "", pinned || u.pin != ""
		if nodes != "" && !u.AnyNode {
			u.Nodes = strings.Split(nodes, ",")
		}
		if err := u.agree(own, standard); err != nil {
			return nil, err
		}
		all = append(all, u)
	}
	return all, rows.Err()
}

// agree resolve o acordo: o que se mostra e o que vale.
func (u *User) agree(own string, standard agreement.Choices) error {
	u.Agreement, u.Own = OwnAgreement, agreement.Choices{}
	switch u.stored {
	case FollowsStandard:
		u.Agreement = FollowsStandard
	case fromBefore:
		u.Own = agreement.Legacy(u.screen).Beyond(standard)
	default:
		if err := json.Unmarshal([]byte(own), &u.Own); err != nil {
			return err
		}
	}
	u.Rights = u.Own.Over(standard).Rights()
	return nil
}

// Find procura um utilizador.
func (s *Store) Find(ctx context.Context, id string) (User, bool, error) {
	all, err := s.List(ctx)
	for _, u := range all {
		if u.ID == id {
			return u, true, err
		}
	}
	return User{}, false, err
}
