package store

import (
	"context"
	"database/sql"

	"bindnet/backend/internal/pairing/model"
)

// SetLocalNames escreve so estas escolhas (os nomes, e se os automaticos ficam desligados): Save nao lhe toca, e uma copia antiga do
// emparelhamento nao a desfaz.
func SetLocalNames(ctx context.Context, db *sql.DB, id string, names []string, off bool) error {
	done, err := db.ExecContext(ctx, `UPDATE mesh_pairings SET local_names = COALESCE(string_to_array(NULLIF($2, ''), ','), '{}'), local_names_off = $3, updated_at = CURRENT_TIMESTAMP WHERE id = $1::uuid`, id, joinList(names), off)
	if err != nil {
		return err
	}
	if changed, err := done.RowsAffected(); err == nil && changed == 0 {
		return model.ErrNotFound
	}
	return nil
}

// SetPeerOfferLocal guarda se o outro da todos os seus servicos locais; changed diz se mudou.
func SetPeerOfferLocal(ctx context.Context, db *sql.DB, id string, local bool) (changed bool, err error) {
	done, err := db.ExecContext(ctx, `UPDATE mesh_pairings SET peer_offer_local = $2 WHERE id = $1::uuid AND peer_offer_local <> $2`, id, local)
	if err != nil {
		return false, err
	}
	rows, err := done.RowsAffected()
	return rows > 0, err
}
