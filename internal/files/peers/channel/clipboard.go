package channel

import (
	"crypto/hmac"

	"bindnet/backend/internal/pairing"
)

// ClipQuery marca um envio para a area de transferencia. O valor e uma prova a
// parte da assinatura do envio: um no antigo ignora-a e recebe um ficheiro.
const ClipQuery = "clip"

// ClipProof mostra que foi quem enviou, e nao alguem pelo caminho, a pedir que
// se copie. signed e o que a assinatura do envio ja cobre.
func ClipProof(pr pairing.Pairing, signed []byte) string {
	return pairing.Sign(pr.SharedKey, "CLIPBOARD", "/api/mesh/pairing/"+pr.ID+"/files/inbox", 0, signed)
}

func ClipProven(pr pairing.Pairing, signed []byte, proof string) bool {
	return hmac.Equal([]byte(proof), []byte(ClipProof(pr, signed)))
}
