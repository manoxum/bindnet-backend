// Package webpush cifra e envia mensagens Web Push (RFC 8291 e 8292) so com
// primitivas da biblioteca padrao do Go; os testes usam os vetores do RFC.
package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

const (
	recordSize = 4096
	// paddedSize: todas as mensagens saem com o mesmo tamanho, para o servico de
	// push nao adivinhar o aviso pelo comprimento.
	paddedSize = 1024
)

var errPayload = errors.New("mensagem de push demasiado grande")

// encrypt devolve o corpo aes128gcm (RFC 8188) para o browser de sub.
func encrypt(sub Subscription, payload []byte) ([]byte, error) {
	server, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return seal(sub, payload, server, salt, paddedSize)
}

// seal cifra com a chave efemera e o sal dados (separado para os vetores).
func seal(sub Subscription, payload []byte, server *ecdh.PrivateKey, salt []byte, size int) ([]byte, error) {
	browser, err := ecdh.P256().NewPublicKey(sub.P256dh)
	if err != nil {
		return nil, err
	}
	shared, err := server.ECDH(browser)
	if err != nil {
		return nil, err
	}
	serverPublic := server.PublicKey().Bytes()
	info := "WebPush: info\x00" + string(sub.P256dh) + string(serverPublic)
	material, err := hkdf.Key(sha256.New, shared, sub.Auth, info, 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, material, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// 0x02 marca o ultimo (e unico) registo; o resto e enchimento a zeros.
	plain := append(append([]byte{}, payload...), 2)
	if len(plain) > size {
		return nil, errPayload
	}
	plain = append(plain, make([]byte, size-len(plain))...)
	header := binary.BigEndian.AppendUint32(append([]byte{}, salt...), recordSize)
	header = append(append(header, byte(len(serverPublic))), serverPublic...)
	return gcm.Seal(header, nonce, plain, nil), nil
}
