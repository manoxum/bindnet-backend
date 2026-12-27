package agentlink

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// Keys sao o que o agente precisa para trocar servicos com um no. Saem da chave
// do emparelhamento, que ele nunca recebe, e sao proprias desta sessao: a de
// controle do mesmo no pode estar aberta ao mesmo tempo.
type Keys struct {
	// ID e Key: identificador e chave dos canais entre os dois agentes.
	ID  [16]byte
	Key []byte
	// Entrance prova ao agente que e o backend a pedir-lhe uma ligacao.
	Entrance []byte
}

// KeysOf deriva as chaves de um emparelhamento (chave partilhada em hexadecimal).
func KeysOf(shared string) Keys {
	secret, _ := hex.DecodeString(shared)
	derive := func(label string) []byte {
		h := hmac.New(sha256.New, secret)
		h.Write([]byte(label))
		return h.Sum(nil)
	}
	keys := Keys{Key: derive("bindnet-tunnel-v1:key"), Entrance: derive("bindnet-tunnel-v1:entrance")}
	copy(keys.ID[:], derive("bindnet-tunnel-v1:id"))
	return keys
}
