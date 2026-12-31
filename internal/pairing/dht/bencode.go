// Package dht e o minimo da DHT mainline (BEP 5) para marcar encontros: procurar quem se
// anunciou sob uma chave e anunciar-se. E um cliente so de leitura (BEP 43): nao responde a
// ninguem, nao guarda nada de outros e nao entra nas tabelas dos nos.
package dht

import (
	"bytes"
	"errors"
	"slices"
	"strconv"
)

// maxDepth de listas e dicionarios dentro uns dos outros: o que se le vem de estranhos.
const maxDepth = 6

var errBencode = errors.New("bencode inválido")

// Encode escreve string, []byte, int, []any e map[string]any.
func Encode(value any) []byte {
	var out bytes.Buffer
	encode(&out, value)
	return out.Bytes()
}

func encode(out *bytes.Buffer, value any) {
	switch v := value.(type) {
	case string:
		out.WriteString(strconv.Itoa(len(v)) + ":" + v)
	case []byte:
		encode(out, string(v))
	case int:
		out.WriteString("i" + strconv.Itoa(v) + "e")
	case []any:
		out.WriteByte('l')
		for _, one := range v {
			encode(out, one)
		}
		out.WriteByte('e')
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		out.WriteByte('d')
		for _, k := range keys {
			encode(out, k)
			encode(out, v[k])
		}
		out.WriteByte('e')
	}
}

// Decode le um valor que ocupa todo o data; os textos saem como string.
func Decode(data []byte) (any, error) {
	value, rest, err := decode(data, 0)
	if err == nil && len(rest) != 0 {
		err = errBencode
	}
	return value, err
}

func decode(data []byte, depth int) (any, []byte, error) {
	if len(data) == 0 || depth > maxDepth {
		return nil, nil, errBencode
	}
	switch first := data[0]; {
	case first == 'i':
		text, rest, ok := bytes.Cut(data[1:], []byte("e"))
		number, err := strconv.Atoi(string(text))
		if !ok || err != nil {
			return nil, nil, errBencode
		}
		return number, rest, nil
	case first == 'l' || first == 'd':
		items, rest := []any{}, data[1:]
		for {
			if len(rest) > 0 && rest[0] == 'e' {
				break
			}
			item, after, err := decode(rest, depth+1)
			if err != nil {
				return nil, nil, err
			}
			items, rest = append(items, item), after
		}
		if first == 'l' {
			return items, rest[1:], nil
		}
		return dictionary(items, rest[1:])
	default:
		text, rest, ok := bytes.Cut(data, []byte(":"))
		size, err := strconv.Atoi(string(text))
		if !ok || err != nil || size < 0 || size > len(rest) {
			return nil, nil, errBencode
		}
		return string(rest[:size]), rest[size:], nil
	}
}

func dictionary(items []any, rest []byte) (any, []byte, error) {
	if len(items)%2 != 0 {
		return nil, nil, errBencode
	}
	made := map[string]any{}
	for i := 0; i < len(items); i += 2 {
		key, ok := items[i].(string)
		if !ok {
			return nil, nil, errBencode
		}
		made[key] = items[i+1]
	}
	return made, rest, nil
}
