package rows

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"
)

// normalize poe um valor na forma comum aos dois motores. Um tipo inesperado e
// um erro (com o nome da coluna, nunca com o valor).
func (c Column) normalize(value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch v := value.(type) {
	case time.Time:
		if c.kind == "TIMESTAMP" {
			return v.UTC().Truncate(time.Microsecond), nil
		}
	case bool:
		if c.kind == "BOOLEAN" {
			return v, nil
		}
	case int64:
		switch c.kind {
		case "INTEGER":
			return v, nil
		case "BOOLEAN":
			return v != 0, nil
		}
	case int32:
		return c.normalize(int64(v))
	case int16:
		return c.normalize(int64(v))
	case float64:
		if c.kind == "REAL" {
			return v, nil
		}
	case string:
		if c.kind == "TEXT" {
			return v, nil
		}
	case []byte:
		if c.kind == "BLOB" {
			return append([]byte{}, v...), nil
		}
	}
	return nil, fmt.Errorf("coluna %s: %T nao cabe em %s", c.name, value, c.kind)
}

// Verify compara as duas tabelas linha a linha, pela chave primaria. O erro diz
// a tabela e a coluna, nunca o conteudo.
func Verify(ctx context.Context, from, to Querier, table string, columns []Column) error {
	want, err := indexRows(ctx, from, table, columns)
	if err != nil {
		return fmt.Errorf("verificar %s na origem: %w", table, err)
	}
	seen := 0
	err = eachRow(ctx, to, table, columns, func(got []any) error {
		original, ok := want[rowKey(columns, got)]
		if !ok {
			return fmt.Errorf("linha a mais no destino")
		}
		for i, c := range columns {
			if !reflect.DeepEqual(original[i], got[i]) {
				return fmt.Errorf("a coluna %s difere", c.name)
			}
		}
		seen++
		return nil
	})
	if err != nil {
		return fmt.Errorf("verificar %s: %w", table, err)
	}
	if seen != len(want) {
		return fmt.Errorf("verificar %s: %d linhas na origem e %d no destino", table, len(want), seen)
	}
	return nil
}

func indexRows(ctx context.Context, q Querier, table string, columns []Column) (map[string][]any, error) {
	index := map[string][]any{}
	err := eachRow(ctx, q, table, columns, func(values []any) error {
		index[rowKey(columns, values)] = values
		return nil
	})
	return index, err
}

func rowKey(columns []Column, values []any) string {
	var key strings.Builder
	for i, c := range columns {
		if c.key {
			fmt.Fprintf(&key, "%q|", fmt.Sprint(values[i]))
		}
	}
	return key.String()
}
