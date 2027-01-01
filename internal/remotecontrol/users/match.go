package users

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"

	"bindnet/backend/internal/remotecontrol/proof"
)

var (
	// ErrNobody: nenhum utilizador entra a partir deste no.
	ErrNobody = errors.New("nenhum utilizador entra a partir deste nó")
	// ErrLocked: demasiados erros deste no.
	ErrLocked = errors.New("este nó está bloqueado por ter errado demasiadas vezes")
	// ErrFar: um PIN escrito de longe; nem se experimenta.
	ErrFar = errors.New("o PIN só serve de perto")
)

// Wrong: nenhum PIN nem senha confere. Blocked: foi este erro que bloqueou; PIN: ha um, que de longe nao serve.
type Wrong struct{ Blocked, PIN bool }

func (Wrong) Error() string { return "senha ou PIN errado" }

// Asked e um pedido de entrada: de que no, se esta perto, e se quem pediu escreveu um PIN.
type Asked struct {
	Node, NodeName string
	Near, PIN      bool
	// Proves confere a prova com uma chave derivada.
	Proves func(key string) (bool, error)
}

// Match descobre que utilizador provou o seu segredo. A senha serve de qualquer lado, o PIN so de perto.
func (s *Store) Match(ctx context.Context, asked Asked) (found User, byPIN bool, err error) {
	all, err := s.List(ctx)
	if err != nil {
		return User{}, false, err
	}
	var able []User
	pins := false
	for _, u := range all {
		if u.Enters(asked.Node) {
			able, pins = append(able, u), pins || u.HasPIN
		}
	}
	if len(able) == 0 {
		return User{}, false, ErrNobody
	}
	tried, err := s.attempts(ctx, asked.Node)
	switch {
	case err != nil:
		return User{}, false, err
	case tried.Locked != nil:
		return User{}, false, ErrLocked
	case asked.PIN && !asked.Near && pins:
		return User{}, false, ErrFar
	}
	for _, u := range able {
		key, pin, err := s.keys(ctx, u, asked.Node)
		if err != nil {
			return User{}, false, err
		}
		right, err := proved(asked, key)
		if err == nil && !right && asked.Near {
			right, err = proved(asked, pin)
			byPIN = right
		}
		if err != nil {
			return User{}, false, err
		}
		if right {
			return u, byPIN, s.entered(ctx, u, asked)
		}
	}
	blocked, err := s.failed(ctx, asked.Node, tried)
	if err != nil {
		return User{}, false, err
	}
	return User{}, false, Wrong{Blocked: blocked, PIN: pins}
}

// proved: sem segredo nunca confere.
func proved(asked Asked, key string) (bool, error) {
	if key == "" {
		return false, nil
	}
	return asked.Proves(key)
}

func (s *Store) entered(ctx context.Context, u User, asked Asked) error {
	if err := s.ResetAttempts(ctx, asked.Node); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE mesh_access_password SET seen_at = CURRENT_TIMESTAMP, seen_node = $2 WHERE id = $1::uuid`, u.ID, asked.NodeName)
	return err
}

// keys sao as chaves deste utilizador para um no. Quem entra de qualquer no ganha-as na primeira vez que e preciso.
func (s *Store) keys(ctx context.Context, u User, node string) (key, pin string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT access_key, pin_key FROM mesh_remote_user_node WHERE user_id = $1::uuid AND pairing_id = $2::uuid`, u.ID, node).Scan(&key, &pin)
	if !errors.Is(err, sql.ErrNoRows) || !u.AnyNode {
		return key, pin, err
	}
	key, pin = Derived(u.secret, node), Derived(u.pin, node)
	return key, pin, link(ctx, s.db, u.ID, node, key, pin)
}

// Derived e o que se guarda por no; sem segredo, nada.
func Derived(secret, node string) string {
	if secret == "" {
		return ""
	}
	return hex.EncodeToString(proof.Key(secret, node))
}
