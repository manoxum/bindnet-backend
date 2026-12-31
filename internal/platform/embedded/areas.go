// Package embedded decide em que base vive cada area do backend enquanto a base
// embutida substitui o PostgreSQL: importa, devolve e junta as copias.
package embedded

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"slices"

	"bindnet/backend/internal/platform/embedded/rows"
	"bindnet/backend/internal/platform/embedded/store"
)

// Modos de BINDNET_EMBEDDED_STORE.
const (
	ModeOff    = "off"    // tudo no PostgreSQL
	ModeOn     = "on"     // as areas convertidas vivem na base embutida
	ModeReturn = "return" // devolve-as ao PostgreSQL e continua la
)

// converted sao as areas convertidas. A ordem conta: as referidas (chaves
// estrangeiras) vem antes das que as referem, nas areas e nas tabelas.
var converted = []struct {
	name   string
	tables []string
}{
	{"snx", []string{"snx_settings", "snx_access"}},
}

func tablesOf(area string) []string {
	for _, c := range converted {
		if c.name == area {
			return c.tables
		}
	}
	return nil
}

// Areas diz em que base vive cada area.
type Areas struct {
	postgres, embedded *sql.DB
	tables             []string // as que vivem na base embutida
}

// OpenAreas prepara as areas segundo o modo. A primeira vez em "on" importa do
// PostgreSQL, que so e lido; dai em diante manda a base embutida. Um erro aqui
// tem de parar o arranque: seguir com a outra base mostraria dados antigos.
func OpenAreas(ctx context.Context, postgres *sql.DB, path, mode string) (*Areas, error) {
	areas := &Areas{postgres: postgres}
	switch mode {
	case "", ModeOff:
		return areas, refuseStale(ctx, path)
	case ModeOn, ModeReturn:
	default:
		return nil, fmt.Errorf("BINDNET_EMBEDDED_STORE: modo desconhecido %q", mode)
	}
	db, err := store.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	for _, c := range converted {
		if err := settle(ctx, postgres, db, c.name, c.tables, mode); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("area %s: %w", c.name, err)
		}
		if mode == ModeOn {
			areas.tables = append(areas.tables, c.tables...)
		}
	}
	if mode == ModeReturn {
		return areas, db.Close()
	}
	areas.embedded = db
	return areas, nil
}

// refuseStale impede que "off" mostre os dados antigos do PostgreSQL quando os
// atuais estao na base embutida.
func refuseStale(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err != nil {
		return nil // nunca se usou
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

func settle(ctx context.Context, postgres, db *sql.DB, name string, tables []string, mode string) error {
	var here bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM embedded_areas WHERE name = $1)`, name).Scan(&here); err != nil {
		return err
	}
	switch {
	case mode == ModeOn && !here:
		if err := rows.Transfer(ctx, postgres, db, db, tables); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO embedded_areas (name, imported_at) VALUES ($1, now())`, name); err != nil {
			return err
		}
		log.Printf("[backend] base embutida: area %s importada e verificada", name)
	case mode == ModeReturn && here:
		if err := rows.Transfer(ctx, db, postgres, db, tables); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM embedded_areas WHERE name = $1`, name); err != nil {
			return err
		}
		log.Printf("[backend] base embutida: area %s devolvida ao PostgreSQL e verificada", name)
	}
	return nil
}

// For devolve a base onde a area vive.
func (a *Areas) For(area string) *sql.DB {
	if a.embedded != nil && tablesOf(area) != nil {
		return a.embedded
	}
	return a.postgres
}

// Holds diz se a tabela vive na base embutida.
func (a *Areas) Holds(table string) bool {
	return a != nil && slices.Contains(a.tables, table)
}

// Active diz se ha areas na base embutida.
func (a *Areas) Active() bool { return a != nil && a.embedded != nil }

// Close fecha a base embutida, se estiver aberta.
func (a *Areas) Close() error {
	if a.embedded == nil {
		return nil
	}
	return a.embedded.Close()
}
