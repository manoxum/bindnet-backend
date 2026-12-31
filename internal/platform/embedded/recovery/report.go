package recovery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"bindnet/backend/internal/platform/embedded"
)

// Table e uma tabela e as suas linhas.
type Table struct {
	Name string
	Rows int
}

// Report diz o que ficou na base nova (conferido linha a linha na importacao) e
// o que tem dados no PostgreSQL e esta versao ainda nao sabe trazer. Enquanto
// Missing tiver tabelas, o PostgreSQL continua a ser necessario.
type Report struct {
	Recovered []Table
	Missing   []Table
}

// inspect confere a integridade da base criada e faz o relatorio.
func inspect(ctx context.Context, postgres *sql.DB, areas *embedded.Areas) (Report, error) {
	var report Report
	db := areas.Database()
	if db == nil {
		return report, errors.New("sem base embutida")
	}
	var state string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check(1)`).Scan(&state); err != nil {
		return report, err
	}
	if state != "ok" {
		return report, fmt.Errorf("a base criada nao esta integra: %s", state)
	}
	var broken int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil {
		return report, err
	}
	if broken > 0 {
		return report, errors.New("a base criada tem referencias sem destino")
	}
	var err error
	if report.Recovered, err = counts(ctx, db, areas.Tables()); err != nil {
		return report, err
	}
	others, err := otherTables(ctx, postgres, areas.Tables())
	if err != nil {
		return report, err
	}
	all, err := counts(ctx, postgres, others)
	report.Missing = slices.DeleteFunc(all, func(t Table) bool { return t.Rows == 0 })
	return report, err
}

// otherTables lista as tabelas do PostgreSQL que nao foram importadas.
func otherTables(ctx context.Context, postgres *sql.DB, imported []string) ([]string, error) {
	rows, err := postgres.QueryContext(ctx, `SELECT tablename FROM pg_tables
		WHERE schemaname = 'public' AND tablename NOT LIKE '\_%' ORDER BY tablename`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if !slices.Contains(imported, name) {
			names = append(names, name)
		}
	}
	return names, rows.Err()
}

func counts(ctx context.Context, db *sql.DB, names []string) ([]Table, error) {
	var tables []Table
	for _, name := range names {
		table := Table{Name: name}
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM "`+name+`"`).Scan(&table.Rows); err != nil {
			return nil, err
		}
		tables = append(tables, table)
	}
	return tables, nil
}
