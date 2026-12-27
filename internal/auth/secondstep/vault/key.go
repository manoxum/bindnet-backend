package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrSealed: o segredo existe mas ja nao se consegue abrir (a chave perdeu-se).
var ErrSealed = errors.New("a chave que protege o código temporário não abre o segredo guardado")

// sealedFor liga o texto cifrado ao seu uso.
var sealedFor = []byte("bindnet/second-step/totp/v1")

// Keyfile e a chave que cifra o segredo do codigo temporario. Fica no volume do
// backend, ao lado de admin.json, e nunca na base: quem leia so a base (ou uma
// copia dela) nao consegue gerar codigos. Tem ficheiro proprio porque o segredo
// de admin.json muda com a senha e ao terminar todas as sessoes.
type Keyfile string

func (path Keyfile) seal(secret []byte) (string, error) {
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
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, secret, sealedFor)), nil
}

func (path Keyfile) unseal(text string) ([]byte, error) {
	aead, err := path.open()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSealed, err)
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(data) < aead.NonceSize() {
		return nil, ErrSealed
	}
	secret, err := aead.Open(nil, data[:aead.NonceSize()], data[aead.NonceSize():], sealedFor)
	if err != nil {
		return nil, ErrSealed
	}
	return secret, nil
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

// create nunca substitui uma chave: perder a anterior inutilizava o segredo.
func (path Keyfile) create() error {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(string(path)), 0700); err != nil {
		return err
	}
	draft, err := os.CreateTemp(filepath.Dir(string(path)), ".second-step-*")
	if err != nil {
		return err
	}
	defer os.Remove(draft.Name())
	_, err = draft.Write(key)
	if err = errors.Join(err, draft.Sync(), draft.Close()); err != nil {
		return err
	}
	// Link falha se ja existir: o ficheiro aparece inteiro ou nao aparece.
	if err := os.Link(draft.Name(), string(path)); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}
