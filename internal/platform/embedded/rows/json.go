package rows

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// WriteJSON escreve as linhas da tabela que passam o filtro, uma a uma, no
// formato do json_agg do PostgreSQL: uma copia feita antes da troca restaura-se
// depois, e vice-versa. O filtro vem da lista das copias, nunca de um pedido.
func WriteJSON(ctx context.Context, q Querier, table, where string, w io.Writer) error {
	columns, err := Describe(ctx, q, table)
	if err != nil {
		return err
	}
	source := table
	if where != "" {
		source += " WHERE " + where
	}
	separator := "["
	err = eachRow(ctx, q, source, columns, func(values []any) error {
		row := make(map[string]any, len(columns))
		for i, c := range columns {
			row[c.name] = values[i]
			if data, ok := values[i].([]byte); ok {
				row[c.name] = bytesPrefix + hex.EncodeToString(data) // o bytea do PostgreSQL
			}
		}
		line, err := json.Marshal(row)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, separator); err != nil {
			return err
		}
		separator = ","
		_, err = w.Write(line)
		return err
	})
	if err != nil {
		return err
	}
	if separator == "[" {
		_, err = io.WriteString(w, "[]")
		return err
	}
	_, err = io.WriteString(w, "]")
	return err
}

// ReadJSON grava as linhas da lista, uma a uma, so com as colunas que ela traz:
// as novas ficam com o valor por omissao.
func ReadJSON(ctx context.Context, q Querier, table string, source io.Reader) error {
	columns, err := Describe(ctx, q, table)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(source)
	if start, err := decoder.Token(); err != nil || start != json.Delim('[') {
		return errors.New("a copia nao traz uma lista de linhas")
	}
	for decoder.More() {
		var row map[string]json.RawMessage
		if err := decoder.Decode(&row); err != nil {
			return err
		}
		if err := insertRow(ctx, q, table, columns, row); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}

func insertRow(ctx context.Context, q Querier, table string, all []Column, row map[string]json.RawMessage) error {
	var columns []Column
	var values []any
	for _, c := range all {
		raw, ok := row[c.name]
		if !ok {
			continue
		}
		value, err := c.decode(raw)
		if err != nil {
			return fmt.Errorf("coluna %s: valor invalido na copia", c.name)
		}
		columns, values = append(columns, c), append(values, value)
	}
	if len(columns) == 0 {
		return errors.New("nenhuma coluna em comum")
	}
	_, err := q.ExecContext(ctx, insertStatement(table, columns), values...)
	return err
}

func (c Column) decode(raw json.RawMessage) (any, error) {
	if string(raw) == "null" {
		return nil, nil
	}
	switch c.kind {
	case "TIMESTAMP":
		return decodeAs[time.Time](raw)
	case "BOOLEAN":
		return decodeAs[bool](raw)
	case "INTEGER":
		return decodeAs[int64](raw)
	case "REAL":
		return decodeAs[float64](raw)
	case "TEXT":
		return decodeAs[string](raw)
	case "BLOB":
		return decodeBytes(raw)
	}
	return nil, fmt.Errorf("tipo %s sem conversao", c.kind)
}

// bytesPrefix e como o PostgreSQL escreve um bytea em JSON.
const bytesPrefix = `\x`

func decodeBytes(raw json.RawMessage) (any, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return nil, err
	}
	encoded, found := strings.CutPrefix(text, bytesPrefix)
	if !found {
		return nil, errors.New("bytes sem o prefixo do PostgreSQL")
	}
	return hex.DecodeString(encoded)
}

func decodeAs[T any](raw json.RawMessage) (any, error) {
	var value T
	err := json.Unmarshal(raw, &value)
	return value, err
}
