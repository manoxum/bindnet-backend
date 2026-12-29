package resume

import (
	"context"
	"database/sql"
	"errors"
)

// key liga a regra em panel_config. Sem ela nada se tranca: so se liga quando todos
// os paineis souberem autorizar, para ninguem ficar de fora.
const key = "session_resume"

func enabled(ctx context.Context, db *sql.DB) (bool, error) {
	var text string
	err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && text == "on", err
}

func load(ctx context.Context, db *sql.DB, id string) (Policy, error) {
	policy := Default
	err := db.QueryRowContext(ctx, `SELECT resume_minutes, reask_hours FROM mesh_session_policy WHERE pairing_id = $1::uuid`, id).
		Scan(&policy.ResumeMinutes, &policy.ReaskHours)
	if errors.Is(err, sql.ErrNoRows) {
		return Default, nil
	}
	return policy, err
}

func save(ctx context.Context, db *sql.DB, id string, policy Policy) error {
	if err := policy.validate(); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `INSERT INTO mesh_session_policy (pairing_id, resume_minutes, reask_hours, updated_at)
		VALUES ($1::uuid, $2, $3, CURRENT_TIMESTAMP)
		ON CONFLICT (pairing_id) DO UPDATE SET resume_minutes = EXCLUDED.resume_minutes, reask_hours = EXCLUDED.reask_hours,
			updated_at = CURRENT_TIMESTAMP`, id, policy.ResumeMinutes, policy.ReaskHours)
	return err
}
