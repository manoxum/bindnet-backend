package phoneswitch

import (
	"context"
	"database/sql"

	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/permissions"
)

// store e a permissao de cada celular e o interruptor; nos ensaios e a fingir.
type store interface {
	Allowed(ctx context.Context, id string) (bool, error)
	Allow(ctx context.Context, id string, allowed bool) error
	Enabled(ctx context.Context) bool
	SetEnabled(ctx context.Context, on bool) error
}

type database struct{ db *sql.DB }

// Sem ninguem o ter dado, o celular nao tem permissao.
func (d database) Allowed(ctx context.Context, id string) (bool, error) {
	return permissions.Granted(ctx, d.db, id, permissions.SystemFind)
}

func (d database) Allow(ctx context.Context, id string, allowed bool) error {
	return permissions.Grant(ctx, d.db, id, permissions.SystemFind, allowed)
}

func (d database) Enabled(ctx context.Context) bool { return byid.Enabled(ctx, d.db) }

func (d database) SetEnabled(ctx context.Context, on bool) error {
	return byid.SetEnabled(ctx, d.db, on)
}
