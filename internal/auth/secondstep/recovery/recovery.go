// Package recovery cria os codigos de recuperacao: cada um entra uma vez, no
// lugar do segundo passo, e so o resumo fica guardado.
package recovery

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"strings"
)

// Count: quantos codigos se entregam de cada vez.
const Count = 10

// 80 bits por codigo: nao se adivinha nem por quem tenha os resumos, por isso
// um SHA-256 simples chega (ao contrario de uma senha escolhida por alguem).
const codeBytes = 10

// Sem I, L, O nem U: ninguem os confunde ao copiar do papel.
var encoding = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// New devolve os codigos para mostrar uma vez e os resumos para guardar.
func New() (codes, digests []string, err error) {
	for range Count {
		raw := make([]byte, codeBytes)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, err
		}
		text := encoding.EncodeToString(raw)
		code := text[0:4] + "-" + text[4:8] + "-" + text[8:12] + "-" + text[12:16]
		digest, _ := Digest(code)
		codes, digests = append(codes, code), append(digests, digest)
	}
	return codes, digests, nil
}

// Digest e o resumo de um codigo escrito pela pessoa, com ou sem hifenes. ok e
// falso se o texto nao tiver a forma de um codigo de recuperacao.
func Digest(text string) (digest string, ok bool) {
	text = strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(text))
	raw, err := encoding.DecodeString(text)
	if err != nil || len(text) != 16 || len(raw) != codeBytes {
		return "", false
	}
	sum := sha256.Sum256(append([]byte("bindnet/recovery/v1:"), raw...))
	return hex.EncodeToString(sum[:]), true
}
