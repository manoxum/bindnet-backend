package hostkeys

import (
	"crypto/hmac"
	"errors"
	"net/http"
	"strconv"

	"golang.org/x/crypto/ssh"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/signing"
)

// Cabecalhos opcionais da resposta que abre a ligacao SSH: a chave do gateway e
// a assinatura dela com a chave do emparelhamento. Um no antigo nao os envia.
const (
	headerKey       = "X-Bindnet-Ssh-Host-Key"
	headerSignature = "X-Bindnet-Ssh-Host-Key-Signature"
	signMethod      = "SSH-HOST-KEY"
)

// Announce escreve em header a chave do gateway, presa ao pedido r.
func Announce(header http.Header, r *http.Request, p model.Pairing, key ssh.PublicKey) {
	value := encode(key)
	header.Set(headerKey, value)
	header.Set(headerSignature, signature(r.Header, p, value))
}

// Announced le a chave que o outro no assinou; nil se ele e antigo. Uma
// assinatura errada e um erro: alguem mexeu na resposta.
func Announced(response *http.Response, p model.Pairing) (ssh.PublicKey, error) {
	value := response.Header.Get(headerKey)
	if value == "" {
		return nil, nil
	}
	if !hmac.Equal([]byte(signature(response.Request.Header, p, value)), []byte(response.Header.Get(headerSignature))) {
		return nil, errors.New("a chave do anfitrião não vem assinada pelo outro Bindnet: ligação recusada")
	}
	return decode(value)
}

// signature inclui a assinatura do pedido, para uma resposta antiga nao servir.
func signature(request http.Header, p model.Pairing, key string) string {
	timestamp, _ := strconv.ParseInt(request.Get(signing.HeaderTimestamp), 10, 64)
	return signing.Sign(p.SharedKey, signMethod, p.ID, timestamp, []byte(key+"\n"+request.Get(signing.HeaderSignature)))
}
