package pairing

import (
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
)

// SetHost liga a consulta ao worker (ver cmd/backend).
func SetHost(lookup HostLookup) { netaddr.SetHost(lookup) }

// RequestSource e o IP de quem fez o pedido, visto pelo nginx; vazio pelo gateway.
func RequestSource(r *http.Request) string { return protocol.RequestSource(r) }

// PeerOffers informa se o outro no oferece name a este.
func PeerOffers(p Pairing, name string) bool { return model.PeerOffers(p, name) }

// PeerReshares informa se o outro no deixa este repartilhar name.
func PeerReshares(p Pairing, name string) bool { return model.PeerReshares(p, name) }

// DirectOnly tira os caminhos pelo gateway.
func DirectOnly(p Pairing) Pairing { return netaddr.DirectOnly(p) }

// PeerStatus e o estado HTTP com que o outro no recusou; 0 se nao respondeu.
func PeerStatus(err error) int { return protocol.PeerStatus(err) }

// Sign assina um pedido entre nos (metodo, caminho, instante e corpo).
func Sign(keyHex, method, path string, timestamp int64, body []byte) string {
	return signing.Sign(keyHex, method, path, timestamp, body)
}

// SignRequest assina um pedido de p das duas maneiras (antiga e nova).
func SignRequest(header http.Header, p Pairing, method, path string, body []byte) {
	protocol.SignRequest(header, p, method, path, body)
}

// CheckAnswer confere a resposta ao pedido que levou a prova request
// (signing.HeaderProof); com um no atualizado so passa a que responde a esse pedido.
func CheckAnswer(header http.Header, p Pairing, path, request string, body []byte) error {
	return protocol.CheckAnswer(header, p, path, request, body)
}

// Verify confere a assinatura e a janela de tempo.
func Verify(keyHex, method, path, timestampRaw, signature string, body []byte, now time.Time) error {
	return signing.Verify(keyHex, method, path, timestampRaw, signature, body, now)
}

// SignedAt confere a assinatura contando a janela a partir do inicio do pedido.
func SignedAt(p Pairing, method, path, timestamp, signature string, body []byte, started time.Time) error {
	return protocol.SignedAt(p, method, path, timestamp, signature, body, started)
}

// Token e o valor do cabecalho X-Bindnet-Pairing que o tunel envia.
func Token(id, sharedKey string) string { return signing.Token(id, sharedKey) }

// EdgeToken e o que o nginx deste no mostra ao backend para levar um pedido a outro.
func EdgeToken(id, sharedKey string) string { return signing.EdgeToken(id, sharedKey) }

// VerificationCode e o codigo mostrado nos dois paineis.
func VerificationCode(publicA, publicB string) string {
	return signing.VerificationCode(publicA, publicB)
}

// WriteSigned responde em JSON com a assinatura do emparelhamento.
func WriteSigned(w http.ResponseWriter, r *http.Request, p Pairing, value any) {
	protocol.WriteSigned(w, r, p, value)
}
