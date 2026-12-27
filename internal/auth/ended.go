package auth

import (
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
