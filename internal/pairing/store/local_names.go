package store

import (
	"context"
	"database/sql"

	"bindnet/backend/internal/pairing/model"
)

// SetLocalNames escreve so esta escolha: Save nao lhe toca, e uma copia antiga do
// emparelhamento nao a desfaz.
func SetLocalNames(ctx context.Context, db *sql.DB, id string, names []string) error {
	done, err := db.ExecContext(ctx, `UPDATE mesh_pairings SET local_names = COALESCE(string_to_array(NULLIF($2, ''), ','), '{}'), updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, id, joinList(names))
	if err != nil {
		return err
	}
	if changed, err := done.RowsAffected(); err == nil && changed == 0 {
		return model.ErrNotFound
	}
	return nil
}
