package phone

import (
	"context"
	"database/sql"

	"bindnet/backend/internal/permissions"
)

// Sem ninguem o ter dado, o celular nao tem permissao.
func loadGrant(ctx context.Context, db *sql.DB, id string) (bool, error) {
	return permissions.Granted(ctx, db, id, permissions.SystemHotspot)
}

func saveGrant(ctx context.Context, db *sql.DB, id string, allowed bool) error {
	return permissions.Grant(ctx, db, id, permissions.SystemHotspot, allowed)
}
