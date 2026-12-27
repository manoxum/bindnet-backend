package signing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"net/url"
)

// O token preso a ligacao: quem pede mostra no TLS um certificado seu (feito no
// arranque, sem autoridade nenhuma) e o token e a prova, com a chave do
// emparelhamento, desse certificado. Copiado para outra ligacao nao vale nada: la
// falta a chave privada. Nao ha relogio nem lista de repetidos, e serve para
// todos os pedidos da ligacao, por isso nao custa tempo por pedido.

const (
	// HeaderBound e <id>.<prova>.
	HeaderBound = "X-Bindnet-Bound"
	// HeaderClientCertificate e o certificado que o nginx viu no TLS
	// ($ssl_client_escaped_cert). So o nginx o escreve.
	HeaderClientCertificate = "X-Bindnet-Client-Certificate"
)

// Bound e o token do emparelhamento id para quem mostra o certificado der.
func Bound(id, sharedKey string, der []byte) string {
	sum := sha256.Sum256(der)
	return id + "." + mac(sharedKey, "bound-token-v1", id, hex.EncodeToString(sum[:]))
}

// ClientCertificate le o certificado que o nginx passou (nil sem um).
func ClientCertificate(escaped string) []byte {
	text, err := url.PathUnescape(escaped)
	if err != nil {
		return nil
	}
	block, _ := pem.Decode([]byte(text))
	if block == nil || block.Type != "CERTIFICATE" {
		return nil
	}
	return block.Bytes
}

// HoldsBound confere o token com o certificado desta ligacao.
func HoldsBound(id, sharedKey, token string, der []byte) bool {
	return sharedKey != "" && len(der) > 0 && hmac.Equal([]byte(Bound(id, sharedKey, der)), []byte(token))
}

// HeaderEdge traz ao backend deste no a prova de que um pedido a outro no vem do
// nginx dele. Nunca sai do computador.
const HeaderEdge = "X-Bindnet-Edge"

// EdgeToken e o valor dela para o emparelhamento id.
func EdgeToken(id, sharedKey string) string { return mac(sharedKey, "edge-token-v1", id)[:48] }
