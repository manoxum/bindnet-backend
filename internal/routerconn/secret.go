// Package routerconn liga o backend a um router de casa por Telnet, com um
// conjunto fechado de operações (ver huawei/). Nunca um comando livre.
package routerconn

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"bindnet/backend/internal/platform/config"
)

// ErrSealed: a senha do router existe mas já não se consegue abrir (a chave perdeu-se).
var ErrSealed = errors.New("a chave que protege a senha do router não abre o segredo guardado")

// routerSealedFor liga o texto cifrado só a este uso: é um domínio próprio,
// sem nada a ver com a CA da malha nem com o segredo do código temporário
// (auth/secondstep/vault) - uma falha num não compromete o outro.
var routerSealedFor = []byte("bindnet/router/telnet/v1")

// DefaultKeyPath fica no volume do backend, nunca na base de dados: quem lê
// só a base (ou uma cópia dela) não consegue decifrar a senha do router.
var DefaultKeyPath = config.DataDir() + "/router.key"

// Keyfile é a chave que cifra a senha do router guardada em router_credentials.
type Keyfile string

func (path Keyfile) Seal(secret string) (string, error) {
	aead, err := path.open()
	if errors.Is(err, os.ErrNotExist) {
		if err = path.create(); err == nil {
			aead, err = path.open()
		}
	}
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(secret), routerSealedFor)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (path Keyfile) Unseal(text string) (string, error) {
	aead, err := path.open()
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSealed, err)
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(data) < aead.NonceSize() {
		return "", ErrSealed
	}
	secret, err := aead.Open(nil, data[:aead.NonceSize()], data[aead.NonceSize():], routerSealedFor)
	if err != nil {
		return "", ErrSealed
	}
	return string(secret), nil
}

func (path Keyfile) open() (cipher.AEAD, error) {
	key, err := os.ReadFile(string(path))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// create nunca substitui uma chave existente: perder a anterior inutilizava
// a senha do router já guardada (ficaria sem forma de abrir).
func (path Keyfile) create() error {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(string(path)), 0700); err != nil {
		return err
	}
	draft, err := os.CreateTemp(filepath.Dir(string(path)), ".router-key-*")
	if err != nil {
		return err
	}
	defer os.Remove(draft.Name())
	_, err = draft.Write(key)
	if err = errors.Join(err, draft.Sync(), draft.Close()); err != nil {
		return err
	}
	// Link falha se já existir: o ficheiro aparece inteiro ou não aparece.
	if err := os.Link(draft.Name(), string(path)); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}
