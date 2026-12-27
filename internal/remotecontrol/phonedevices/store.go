package phonedevices

import (
	"context"
	"database/sql"
	"errors"
)

const columns = `grant_id, state, minutes, granted_at, expires_at, started_at, asked_at, asked_minutes`

func (g *Grant) fields() []any {
	return []any{&g.ID, &g.State, &g.Minutes, &g.GrantedAt, &g.ExpiresAt, &g.StartedAt, &g.AskedAt, &g.AskedMinutes}
}

// loadAll le as autorizacoes por emparelhamento e aparelho.
func loadAll(ctx context.Context, db *sql.DB) (map[slot]Grant, error) {
	rows, err := db.QueryContext(ctx, `SELECT pairing_id::text, device, `+columns+` FROM mesh_phone_devices`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[slot]Grant{}
	for rows.Next() {
		var at slot
		var g Grant
		if err := rows.Scan(append([]any{&at.pairing, &at.device}, g.fields()...)...); err != nil {
			return nil, err
		}
		all[at] = g
	}
	return all, rows.Err()
}

func load(ctx context.Context, db *sql.DB, at slot) (Grant, error) {
	g := Grant{State: StateNone}
	err := db.QueryRowContext(ctx, `SELECT `+columns+` FROM mesh_phone_devices WHERE pairing_id = $1::uuid AND device = $2`, at.pairing, at.device).Scan(g.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return g, nil
	}
	return g, err
}

func save(ctx context.Context, db *sql.DB, at slot, g Grant) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO mesh_phone_devices (pairing_id, device, `+columns+`, updated_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, CURRENT_TIMESTAMP)
		ON CONFLICT (pairing_id, device) DO UPDATE SET grant_id = EXCLUDED.grant_id, state = EXCLUDED.state, minutes = EXCLUDED.minutes,
			granted_at = EXCLUDED.granted_at, expires_at = EXCLUDED.expires_at, started_at = EXCLUDED.started_at,
			asked_at = EXCLUDED.asked_at, asked_minutes = EXCLUDED.asked_minutes, updated_at = CURRENT_TIMESTAMP`,
		at.pairing, at.device, g.ID, g.State, g.Minutes, g.GrantedAt, g.ExpiresAt, g.StartedAt, g.AskedAt, g.AskedMinutes)
	return err
}
