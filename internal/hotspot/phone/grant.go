package phone

import (
	"context"
	"database/sql"
	"errors"
)

// Sem linha, o celular nao tem permissao.
func loadGrant(ctx context.Context, db *sql.DB, id string) (bool, error) {
	var allowed bool
	err := db.QueryRowContext(ctx, `SELECT allowed FROM mesh_mobile_hotspot WHERE pairing_id = $1::uuid`, id).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return allowed, err
}

func saveGrant(ctx context.Context, db *sql.DB, id string, allowed bool) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO mesh_mobile_hotspot (pairing_id, allowed, updated_at)
		VALUES ($1::uuid, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (pairing_id) DO UPDATE SET allowed = EXCLUDED.allowed, updated_at = CURRENT_TIMESTAMP`, id, allowed)
	return err
}
