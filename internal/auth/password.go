package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
)

// ErrNotConfigured: instalacao nova, sem administrador gravado nem no ambiente.
// Quem o cria e o assistente do primeiro arranque (internal/firstrun).
var ErrNotConfigured = errors.New("o Bindnet ainda nao tem administrador")

// Create grava o primeiro administrador; recusa se ja houver um.
func Create(username, password string) (*Administrator, error) {
	return createAt(adminPath, username, password)
}

func createAt(path, username, password string) (*Administrator, error) {
	if _, exists, err := loadAdmin(path); err != nil {
		return nil, err
	} else if exists {
		return nil, errors.New("o administrador ja existe")
	}
	admin, err := newAdministrator(username, password)
	if err != nil {
		return nil, err
	}
	admin.path = path
	return admin, saveAdmin(path, admin)
}

const passwordIterations = 200_000

// derivePassword deriva uma chave a partir da senha usando HMAC-SHA256
// iterado, sem adicionar dependencias fora da biblioteca padrao.
func derivePassword(password string, salt []byte) []byte {
	key := append([]byte{}, salt...)
	for i := 0; i < passwordIterations; i++ {
		mac := hmac.New(sha256.New, []byte(password))
		mac.Write(key)
		key = mac.Sum(nil)
	}
	return key
}

func (a *Administrator) validPassword(password string) bool {
	salt, err := hex.DecodeString(a.SaltHex)
	if err != nil {
		return false
	}
	expectedHash, err := hex.DecodeString(a.HashHex)
	if err != nil {
		return false
	}
	receivedHash := derivePassword(password, salt)
	return subtle.ConstantTimeCompare(receivedHash, expectedHash) == 1
}

func (a *Administrator) secret() []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	secret, _ := hex.DecodeString(a.SecretHex)
	return secret
}
