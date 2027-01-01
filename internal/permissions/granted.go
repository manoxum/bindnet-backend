package permissions

import (
	"context"
	"database/sql"
)

// Granted diz se um celular pode usar uma das folhas com tabela propria, contando com o grupo onde esta.
func Granted(ctx context.Context, db *sql.DB, id, key string) (bool, error) {
	chosen, err := Load(ctx, db, id)
	return err == nil && Level(true, chosen, key) == On, err
}

// Grant e o interruptor do cartao proprio dessa folha: da-la abre tambem o grupo, senao nao valia.
func Grant(ctx context.Context, db *sql.DB, id, key string, allowed bool) error {
	changes := Choices{key: Off}
	if allowed {
		changes = Choices{key: On, "system": On}
	}
	return Save(ctx, db, id, true, changes)
}
