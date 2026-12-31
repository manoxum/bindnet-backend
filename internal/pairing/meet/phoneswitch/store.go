package phoneswitch

import (
	"context"
	"database/sql"
	"errors"

	"bindnet/backend/internal/pairing/meet/byid"
)

// store e a permissao de cada celular e o interruptor; nos ensaios e a fingir.
type store interface {
	Allowed(ctx context.Context, id string) (bool, error)
	Allow(ctx context.Context, id string, allowed bool) error
	Enabled(ctx context.Context) bool
	SetEnabled(ctx context.Context, on bool) error
}

type database struct{ db *sql.DB }

// Sem linha, o celular nao tem permissao.
func (d database) Allowed(ctx context.Context, id string) (bool, error) {
	var allowed bool
	err := d.db.QueryRowContext(ctx, `SELECT allowed FROM mesh_mobile_find_by_id WHERE pairing_id = $1::uuid`, id).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return allowed, err
}

func (d database) Allow(ctx context.Context, id string, allowed bool) error {
	_, err := d.db.ExecContext(ctx, `
		INSERT INTO mesh_mobile_find_by_id (pairing_id, allowed, updated_at)
		VALUES ($1::uuid, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (pairing_id) DO UPDATE SET allowed = EXCLUDED.allowed, updated_at = CURRENT_TIMESTAMP`, id, allowed)
	return err
}

func (d database) Enabled(ctx context.Context) bool { return byid.Enabled(ctx, d.db) }

func (d database) SetEnabled(ctx context.Context, on bool) error {
	return byid.SetEnabled(ctx, d.db, on)
}
