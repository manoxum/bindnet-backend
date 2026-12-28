// Package bindnetid calcula o ID de um Bindnet, o numero que a pessoa le e escreve
// em vez de um endereco. Sai do fingerprint (que ja e publico na descoberta), por isso
// nao e senha nem prova de nada: so localiza. Quem prova e o codigo do emparelhamento.
package bindnetid

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
)

const (
	digits = 12
	space  = 1_000_000_000_000 // 10^digits
)

// Of devolve o ID ("123 456 789 012") do fingerprint; "" sem fingerprint.
// O app Android faz a mesma conta (core/pairing/BindnetId.kt).
func Of(fingerprint string) string {
	if fingerprint == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("bindnet-id-v1:" + fingerprint))
	number := fmt.Sprintf("%0*d", digits, binary.BigEndian.Uint64(sum[:8])%space)
	return number[:3] + " " + number[3:6] + " " + number[6:9] + " " + number[9:]
}

// Parse aceita o ID como a pessoa o escreve (espacos e hifens) e devolve-o na forma de
// Of. Pontos e dois pontos nunca: um IP com 12 algarismos nao e um ID.
func Parse(raw string) (string, bool) {
	number := strings.NewReplacer(" ", "", "-", "", "\u00a0", "").Replace(strings.TrimSpace(raw))
	if len(number) != digits || strings.Trim(number, "0123456789") != "" {
		return "", false
	}
	return number[:3] + " " + number[3:6] + " " + number[6:9] + " " + number[9:], true
}
