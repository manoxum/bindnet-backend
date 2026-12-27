package auth

import (
	"crypto/rand"
	"encoding/hex"
	"maps"
	"time"
)

// ended diz se a pessoa ja saiu desta sessao.
func (a *Administrator) ended(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, found := a.Ended[id]
	return id != "" && found
}

// end termina uma sessao em definitivo: uma copia do cookie deixa de servir.
// O registo so fica enquanto o token ainda pudesse valer.
func (a *Administrator) end(s session) error {
	if s.ID == "" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	maps.DeleteFunc(a.Ended, func(_ string, until int64) bool { return until < now.Unix() })
	if a.Ended == nil {
		a.Ended = map[string]int64{}
	}
	// A mesma sessao pode ter sido renovada noutro separador: conta o prazo inteiro.
	a.Ended[s.ID] = now.Add(sessionLifetime).Unix()
	if a.path == "" {
		return nil
	}
	return saveAdmin(a.path, a)
}

// endAll termina todas as sessoes de uma vez: troca o segredo que assina os
// tokens. E a unica forma de acabar com os tokens antigos, sem identificador.
func (a *Administrator) endAll() error {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	previous, ended := a.SecretHex, a.Ended
	a.SecretHex, a.Ended = hex.EncodeToString(secret), nil
	if a.path == "" {
		return nil
	}
	// Sem ficar guardado, um reinicio devolvia a validade aos tokens antigos.
	if err := saveAdmin(a.path, a); err != nil {
		a.SecretHex, a.Ended = previous, ended
		return err
	}
	return nil
}
