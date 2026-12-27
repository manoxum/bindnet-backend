// Package proof faz a prova de que quem pede uma sessao sabe a senha do outro lado,
// sem a senha passar pela rede.
package proof

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// Caro de proposito: quem leve a base de dados tem de o pagar por tentativa.
const rounds = 200_000

// Key e o que se guarda de uma senha. O app Android (AccessProof) faz a mesma conta.
func Key(password, pairingID string) []byte {
	key, err := pbkdf2.Key(sha256.New, password, []byte("bindnet-remote-password:"+pairingID), rounds, sha256.Size)
	if err != nil {
		panic(err) // so com parametros impossiveis
	}
	return key
}

func hmacOf(key, text []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(text)
	return mac.Sum(nil)
}

// Of e a prova da senha para o pedido subject. Leva a chave do emparelhamento:
// sem ela, quem apanhe a prova nao consegue experimentar senhas em casa. Parte da
// chave derivada que ja estava guardada, por isso as senhas definidas antes disto
// continuam a servir.
func Of(key []byte, sharedKey, subject string) (string, error) {
	shared, err := hex.DecodeString(sharedKey)
	if err != nil || len(shared) < sha256.Size {
		return "", errors.New("este emparelhamento não tem uma chave válida; volte a emparelhar")
	}
	bound := hmacOf(shared, append([]byte("bindnet-remote-password-v2:"), key...))
	return hex.EncodeToString(hmacOf(bound, []byte("bindnet-remote-proof:"+subject))), nil
}
