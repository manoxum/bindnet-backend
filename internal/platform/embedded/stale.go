package embedded

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"bindnet/backend/internal/platform/embedded/store"
)

// refuseStale impede que "off" mostre os dados antigos do PostgreSQL quando os
// atuais estao na base embutida.
func refuseStale(ctx context.Context, path string) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil // nunca se usou
	} else if err != nil {
		// Sem saber se ha dados la, seguir podia mostrar os antigos.
		return fmt.Errorf("ver a base embutida: %w", err)
	}
	db, err := store.Open(ctx, path)
	if err != nil {
		return fmt.Errorf("%w (para a abandonar e voltar aos dados do PostgreSQL, tire o ficheiro dali)", err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM embedded_areas`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("ha %d area(s) na base embutida: arranque uma vez com BINDNET_EMBEDDED_STORE=return para as devolver ao PostgreSQL", count)
	}
	return nil
}
