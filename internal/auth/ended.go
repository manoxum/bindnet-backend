package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"maps"
	"net/http"
	"strings"
	"time"
)

// SessionRef identifica a sessao do pedido para lhe ligar outras coisas (as
// inscricoes de push). Nao serve para entrar e deixa de valer com a sessao.
func SessionRef(r *http.Request, admin *Administrator) (string, bool) {
	s, ok := current(r, admin)
	return admin.ref(s.ID), ok && s.ID != ""
}

func (a *Administrator) ref(id string) string { return id + "." + sign("ref:"+id, a.secret()) }

// RefActive diz se a sessao de ref continua aberta. Mudar a senha muda o
// segredo e termina todas.
func (a *Administrator) RefActive(ref string) bool {
	id, _, _ := strings.Cut(ref, ".")
	return id != "" && hmac.Equal([]byte(ref), []byte(a.ref(id))) && !a.ended(id)
}

// OnSessionEnd chama fn, com a referencia, quando uma sessao termina.
func (a *Administrator) OnSessionEnd(fn func(ref string)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.onEnd = append(a.onEnd, fn)
}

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
	err := a.markEnded(s)
	a.mu.Lock()
	listeners := a.onEnd
	a.mu.Unlock()
	for _, fn := range listeners {
		fn(a.ref(s.ID))
	}
	return err
}

func (a *Administrator) markEnded(s session) error {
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
