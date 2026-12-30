package folders

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"bindnet/backend/internal/pairing"
)

const columns = `id, pairing_id::text, direction, name, write, gateway, minutes, state, expires_at, linked, notice, updated_at, removable`

func scan(row interface{ Scan(...any) error }) (Folder, error) {
	var f Folder
	err := row.Scan(&f.ID, &f.PairingID, &f.Direction, &f.Name, &f.Write, &f.Gateway, &f.Minutes, &f.State, &f.ExpiresAt, &f.Linked, &f.Notice, &f.UpdatedAt, &f.Removable)
	return f, err
}

func loadAll(ctx context.Context, db *sql.DB) ([]Folder, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+columns+` FROM mesh_folders ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []Folder{}
	for rows.Next() {
		f, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, f)
	}
	return all, rows.Err()
}

func load(ctx context.Context, db *sql.DB, id string) (Folder, error) {
	f, err := scan(db.QueryRowContext(ctx, `SELECT `+columns+` FROM mesh_folders WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		err = pairing.ErrNotFound
	}
	return f, err
}

func save(ctx context.Context, db *sql.DB, f Folder) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO mesh_folders (id, pairing_id, direction, name, write, gateway, minutes, state, expires_at, linked, notice, updated_at, removable)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, CURRENT_TIMESTAMP, $12)
		ON CONFLICT (id) DO UPDATE SET write = EXCLUDED.write, minutes = EXCLUDED.minutes, gateway = EXCLUDED.gateway, state = EXCLUDED.state, expires_at = EXCLUDED.expires_at,
			linked = EXCLUDED.linked, notice = EXCLUDED.notice, updated_at = CURRENT_TIMESTAMP`,
		f.ID, f.PairingID, f.Direction, f.Name, f.Write, f.Gateway, f.Minutes, f.State, f.ExpiresAt, f.Linked, f.Notice, f.Removable)
	return err
}

func remove(ctx context.Context, db *sql.DB, id string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM mesh_folders WHERE id = $1`, id)
	return err
}

// forget apaga o que ja acabou ha muito e de que o outro lado ja sabe.
func forget(ctx context.Context, db *sql.DB, now time.Time) {
	_, _ = db.ExecContext(ctx, `DELETE FROM mesh_folders WHERE NOT notice AND state IN ('declined', 'ended') AND updated_at < $1`, now.Add(-keepEnded))
}
