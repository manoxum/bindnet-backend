package pushtest

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
)

func mac(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for _, part := range parts {
		h.Write(part)
	}
	return h.Sum(nil)
}

// Decrypt faz o papel do browser. Segue os passos do RFC 8291 com HMAC, sem
// partilhar codigo com quem cifra, para um erro la nao se anular aqui.
func Decrypt(browser *ecdh.PrivateKey, auth, body []byte) ([]byte, error) {
	if len(body) < 86 || body[20] != 65 {
		return nil, errors.New("cabecalho partido")
	}
	salt, serverPublic := body[:16], body[21:86]
	server, err := ecdh.P256().NewPublicKey(serverPublic)
	if err != nil {
		return nil, err
	}
	shared, err := browser.ECDH(server)
	if err != nil {
		return nil, err
	}
	one := []byte{1}
	material := mac(mac(auth, shared), []byte("WebPush: info\x00"), browser.PublicKey().Bytes(), serverPublic, one)
	prk := mac(salt, material)
	block, err := aes.NewCipher(mac(prk, []byte("Content-Encoding: aes128gcm\x00"), one)[:16])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, mac(prk, []byte("Content-Encoding: nonce\x00"), one)[:12], body[86:], nil)
	if err != nil {
		return nil, err
	}
	plain = bytes.TrimRight(plain, "\x00")
	if len(plain) == 0 || plain[len(plain)-1] != 2 {
		return nil, errors.New("enchimento partido")
	}
	return plain[:len(plain)-1], nil
}
