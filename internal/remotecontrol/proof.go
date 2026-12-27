package remotecontrol

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// accessKey e o app Android (PairingClient) tem de fazer a mesma conta.
func accessKey(password, pairingID string) []byte {
	key, err := pbkdf2.Key(sha256.New, password, []byte("bindnet-remote-password:"+pairingID), passwordRounds, sha256.Size)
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

// proofOf e a prova da senha para o pedido grantID. Leva a chave do emparelhamento:
// sem ela, quem apanhe a prova nao consegue experimentar senhas em casa. Parte da
// chave derivada que ja estava guardada, por isso as senhas definidas antes disto
// continuam a servir.
func proofOf(key []byte, sharedKey, grantID string) (string, error) {
	shared, err := hex.DecodeString(sharedKey)
	if err != nil || len(shared) < sha256.Size {
		return "", errors.New("este emparelhamento não tem uma chave válida; volte a emparelhar")
	}
	bound := hmacOf(shared, append([]byte("bindnet-remote-password-v2:"), key...))
	return hex.EncodeToString(hmacOf(bound, []byte("bindnet-remote-proof:"+grantID))), nil
}
