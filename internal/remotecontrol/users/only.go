package users

import (
	"context"

	"bindnet/backend/internal/strength"
)

// SetOnly define a senha de um so no, como antes de haver utilizadores: guarda-se so a chave derivada, num utilizador
// com o nome desse no.
func (s *Store) SetOnly(ctx context.Context, node, name, password string, screen bool) error {
	if weak := strength.Password(password); weak != nil {
		return weak
	}
	all, err := s.List(ctx)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, u := range all {
		if u.only(node) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM mesh_access_password WHERE id = $1::uuid`, u.ID); err != nil {
				return err
			}
		}
	}
	u := User{stored: fromBefore, screen: screen}
	if err := tx.QueryRowContext(ctx, `INSERT INTO mesh_access_password (name, screen) VALUES (COALESCE(NULLIF(left($1, 60), ''), 'Nó emparelhado'), $2)
		RETURNING id::text`, name, screen).Scan(&u.ID); err != nil {
		return err
	}
	if err := link(ctx, tx, u.ID, node, Derived(password, node), ""); err != nil {
		return err
	}
	if err := distinct(ctx, tx, u); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mesh_remote_attempts WHERE pairing_id = $1::uuid`, node); err != nil {
		return err
	}
	return tx.Commit()
}

// only: uma senha guardada so para este no.
func (u User) only(node string) bool {
	return u.stored == fromBefore && u.secret == "" && u.pin == "" && len(u.Nodes) == 1 && u.Nodes[0] == node
}

// Unlink tira a um no os utilizadores que nao entram de qualquer lado; os que so serviam para ele apagam-se.
func (s *Store) Unlink(ctx context.Context, node string) error {
	all, err := s.List(ctx)
	if err != nil {
		return err
	}
	for _, u := range all {
		if u.only(node) {
			if err := s.Delete(ctx, u.ID); err != nil {
				return err
			}
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM mesh_remote_password WHERE pairing_id = $1::uuid`, node); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM mesh_remote_user_node n USING mesh_access_password a
		WHERE n.user_id = a.id AND NOT a.any_node AND n.pairing_id = $1::uuid`, node)
	return err
}
