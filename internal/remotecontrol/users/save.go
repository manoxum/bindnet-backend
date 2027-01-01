package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"bindnet/backend/internal/remotecontrol/users/agreement"
)

var errSameSecret = errors.New("outro utilizador já entra com esse PIN ou essa senha a partir dos mesmos nós; escolha outro")

// Save cria (id vazio) ou altera um utilizador. live: os nos emparelhados e se o emparelhamento ja vale.
func (s *Store) Save(ctx context.Context, id string, in Input, live map[string]bool) (User, error) {
	if err := in.check(); err != nil {
		return User{}, err
	}
	var before User
	if id != "" {
		found, known, err := s.Find(ctx, id)
		if err != nil {
			return User{}, err
		}
		if !known {
			return User{}, ErrGone
		}
		before = found
	}
	if err := in.allowed(before, live); err != nil {
		return User{}, err
	}
	standard, err := agreement.Standard(ctx, s.db)
	if err != nil {
		return User{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()
	after := before.changed(in)
	if after.ID, err = write(ctx, tx, after, in.Own.Beyond(standard)); err != nil {
		return User{}, err
	}
	if err := relink(ctx, tx, before, after, in, live); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	saved, _, err := s.Find(ctx, after.ID)
	return saved, err
}

// changed e o utilizador com os segredos e o acordo que vai ter.
func (u User) changed(in Input) User {
	u.Name, u.Enabled, u.AnyNode, u.stored, u.screen = in.Name, in.Enabled, in.AnyNode, in.Agreement, in.Screen
	if in.Before {
		u.stored = fromBefore
	}
	if in.Password != "" || in.DropPassword {
		u.secret = in.Password
	}
	if in.PIN != "" || in.DropPIN {
		u.pin = in.PIN
	}
	return u
}

func write(ctx context.Context, tx *sql.Tx, u User, own agreement.Choices) (id string, err error) {
	if own == nil || u.stored != OwnAgreement {
		own = agreement.Choices{}
	}
	raw, err := json.Marshal(own)
	if err != nil {
		return "", err
	}
	if u.ID == "" {
		err = tx.QueryRowContext(ctx, `INSERT INTO mesh_access_password (name, enabled, any_node, agreement, screen, secret, pin, own)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb) RETURNING id::text`, u.Name, u.Enabled, u.AnyNode, u.stored, u.screen, u.secret, u.pin, string(raw)).Scan(&id)
		return id, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE mesh_access_password SET name = $2, enabled = $3, any_node = $4, agreement = $5, screen = $6, secret = $7, pin = $8,
		own = $9::jsonb WHERE id = $1::uuid RETURNING id::text`, u.ID, u.Name, u.Enabled, u.AnyNode, u.stored, u.screen, u.secret, u.pin, string(raw)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrGone
	}
	if err != nil {
		return "", err
	}
	// A linha de antes ja nao diz a verdade: a versao anterior nao pode voltar a aceita-la.
	_, err = tx.ExecContext(ctx, `DELETE FROM mesh_remote_password WHERE password_id = $1::uuid`, u.ID)
	return id, err
}

// Delete apaga um utilizador e, com ele, de onde entrava.
func (s *Store) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM mesh_access_password WHERE id::text = $1`, id)
	return err
}

// SuspendAll deixa todos sem poder entrar, sem apagar nada, e diz quantos podiam.
func (s *Store) SuspendAll(ctx context.Context) (int, error) {
	if err := s.adopt(ctx); err != nil {
		return 0, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM mesh_remote_password`); err != nil {
		return 0, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE mesh_access_password SET enabled = false WHERE enabled`)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	return int(count), err
}
