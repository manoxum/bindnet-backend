// Package rows passa linhas entre a base embutida e o PostgreSQL, com
// verificacao, e de e para o JSON das copias de seguranca.
package rows

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Querier e uma base ou uma transacao.
type Querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// Column e uma coluna da base embutida.
type Column struct {
	name string
	kind string // TEXT, INTEGER, REAL, BOOLEAN, TIMESTAMP ou BLOB
	key  bool
}

// Describe le as colunas da tabela na base embutida, que e quem manda no
// formato. O nome vem sempre de Areas, nunca de um pedido.
func Describe(ctx context.Context, q Querier, table string) ([]Column, error) {
	rows, err := q.QueryContext(ctx, `SELECT name, type, pk FROM pragma_table_info($1) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []Column
	keys := 0
	for rows.Next() {
		var c Column
		var pk int
		if err := rows.Scan(&c.name, &c.kind, &pk); err != nil {
			return nil, err
		}
		if c.key = pk > 0; c.key {
			keys++
		}
		columns = append(columns, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if keys == 0 {
		return nil, fmt.Errorf("tabela %s sem chave primaria na base embutida", table)
	}
	return columns, nil
}

func names(columns []Column) string {
	list := make([]string, len(columns))
	for i, c := range columns {
		list[i] = `"` + c.name + `"`
	}
	return strings.Join(list, ", ")
}

func insertStatement(table string, columns []Column) string {
	marks := make([]string, len(columns))
	for i := range marks {
		marks[i] = fmt.Sprintf("$%d", i+1)
	}
	return `INSERT INTO ` + table + ` (` + names(columns) + `) VALUES (` + strings.Join(marks, ", ") + `)`
}
