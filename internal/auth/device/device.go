// Package device da a cada browser que ja entrou no painel a sua propria conta
// de tentativas de senha: quem gasta a conta global, de fora, nao o deixa a porta.
package device

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	cookieName = "bindnet_device"
	lifetime   = 400 * 24 * time.Hour
	// attempts por window: os mesmos numeros da conta global.
	attempts = 10
	window   = time.Minute
	// maxKnown: so entra aqui quem ja acertou a senha; o resto usa a conta global.
	maxKnown = 64
)

type count struct {
	started time.Time
	used    int
}

// Known conta as tentativas de cada browser conhecido.
type Known struct {
	mu     sync.Mutex
	counts map[string]*count
}

func sign(id string, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("device:" + id))
	return hex.EncodeToString(mac.Sum(nil))
}

// id devolve o identificador do browser, se o cookie foi dado por este painel.
func id(r *http.Request, secret []byte) string {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	name, signature, ok := strings.Cut(cookie.Value, ".")
	if !ok || len(name) != 32 || !hmac.Equal([]byte(sign(name, secret)), []byte(signature)) {
		return ""
	}
	return name
}

// Reserve conta uma tentativa na conta deste browser. known vem falso quando
// ele nunca entrou aqui (ou ja ha browsers conhecidos demais): conta na global.
func (k *Known) Reserve(r *http.Request, secret []byte, now time.Time) (wait time.Duration, allowed, known bool) {
	name := id(r, secret)
	if name == "" {
		return 0, false, false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	c := k.counts[name]
	if c == nil {
		for other, old := range k.counts {
			if now.Sub(old.started) >= window {
				delete(k.counts, other)
			}
		}
		if len(k.counts) >= maxKnown {
			return 0, false, false
		}
		if k.counts == nil {
			k.counts = map[string]*count{}
		}
		c = &count{}
		k.counts[name] = c
	}
	if now.Sub(c.started) >= window {
		c.started, c.used = now, 0
	}
	if c.used >= attempts {
		return window - now.Sub(c.started), false, true
	}
	c.used++
	return 0, true, true
}

// Remember marca o browser que acabou de entrar. O cookie so serve para contar
// tentativas: nao abre sessao nenhuma, e deixa de valer com o segredo das sessoes.
func (k *Known) Remember(w http.ResponseWriter, r *http.Request, secret []byte, secure bool) {
	name := id(r, secret)
	if name == "" {
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return
		}
		name = hex.EncodeToString(raw)
	}
	k.mu.Lock()
	delete(k.counts, name)
	k.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: name + "." + sign(name, secret), Path: "/api/auth", Secure: secure, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(lifetime.Seconds()), Expires: time.Now().Add(lifetime),
	})
}
