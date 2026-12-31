package rows

import (
	"context"
	"database/sql"
	"fmt"
)

// Transfer substitui as tabelas de "to" pelas de "from", numa so transacao, e
// confirma linha a linha antes de a fechar: se algo diferir, nada muda. Serve
// nos dois sentidos (importar do PostgreSQL e devolver-lhe os dados), e
// repeti-la da o mesmo resultado. shape e a base embutida, qualquer que seja o
// lado em que esta.
func Transfer(ctx context.Context, from, to, shape *sql.DB, tables []string) error {
	source, err := from.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: isolation(from == shape)})
	if err != nil {
		return err
	}
	defer source.Rollback()
	target, err := to.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer target.Rollback()
	inner := target
	if from == shape {
		inner = source
	}
	for i := len(tables) - 1; i >= 0; i-- { // filhas antes das que elas referem
		if _, err := target.ExecContext(ctx, `DELETE FROM `+tables[i]); err != nil {
			return fmt.Errorf("limpar %s: %w", tables[i], err)
		}
	}
	for _, table := range tables {
		columns, err := Describe(ctx, inner, table)
		if err != nil {
			return err
		}
		if err := copyTable(ctx, source, target, table, columns); err != nil {
			return fmt.Errorf("copiar %s: %w", table, err)
		}
		if err := Verify(ctx, source, target, table, columns); err != nil {
			return err
		}
	}
	return target.Commit()
}

// isolation: no PostgreSQL todas as tabelas tem de vir do mesmo instante; no
// SQLite uma transacao ja o garante.
func isolation(isEmbedded bool) sql.IsolationLevel {
	if isEmbedded {
		return sql.LevelDefault
	}
	return sql.LevelRepeatableRead
}

func copyTable(ctx context.Context, from, to Querier, table string, columns []Column) error {
	insert := insertStatement(table, columns)
	return eachRow(ctx, from, table, columns, func(values []any) error {
		_, err := to.ExecContext(ctx, insert, values...)
		return err
	})
}

// eachRow le "SELECT *" (table pode trazer um filtro): uma coluna que so exista
// na origem tem de parar a copia, em vez de se perder em silencio.
func eachRow(ctx context.Context, q Querier, table string, columns []Column, visit func([]any) error) error {
	rows, err := q.QueryContext(ctx, `SELECT * FROM `+table)
	if err != nil {
		return err
	}
	defer rows.Close()
	present, err := rows.Columns()
	if err != nil {
		return err
	}
	position := map[string]int{}
	for i, c := range columns {
		position[c.name] = i
	}
	order := make([]int, len(present))
	for i, name := range present {
		at, known := position[name]
		if !known {
			return fmt.Errorf("coluna %s sem lugar no destino", name)
		}
		order[i] = at
	}
	if len(present) != len(columns) {
		return fmt.Errorf("a origem tem %d colunas e o destino %d", len(present), len(columns))
	}
	for rows.Next() {
		raw, targets := make([]any, len(columns)), make([]any, len(columns))
		for i, at := range order {
			targets[i] = &raw[at]
		}
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		for i, c := range columns {
			if raw[i], err = c.normalize(raw[i]); err != nil {
				return err
			}
		}
		if err := visit(raw); err != nil {
			return err
		}
	}
	return rows.Err()
}
