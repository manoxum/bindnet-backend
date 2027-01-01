// Package auth guarda o administrador do painel e a protecao de sessao
// (cookie httpOnly assinado com HMAC-SHA256, sem dependencia externa). Os
// pacotes de rota usam RequireSession/SessionUser/Administrator.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// sessionLifetime: prazo compativel com o limite de 400 dias do Chrome; cada
// visita renova-o.
const sessionLifetime = 400 * 24 * time.Hour

// legacyUntil: ate quando valem os tokens antigos, sem identificador (iguais em
// todas as sessoes e impossiveis de terminar). Cada visita ao painel troca-os.
var legacyUntil = time.Date(2027, time.March, 31, 0, 0, 0, 0, time.UTC)

type session struct {
	Username string `json:"username"`
	ID       string `json:"id,omitempty"`
	Exp      int64  `json:"exp,omitempty"`
}

func newSession(username string) (session, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return session{}, err
	}
	return session{Username: username, ID: hex.EncodeToString(id)}, nil
}

// issueToken cria um token assinado (payload base64url + assinatura
// HMAC-SHA256) - um substituto minimalista de JWT sem depender de
// bibliotecas externas, guardado num cookie httpOnly.
func issueToken(s session, secret []byte) (string, error) {
	s.Exp = time.Now().Add(sessionLifetime).Unix()
	payload, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(payload)
	return payloadB64 + "." + sign(payloadB64, secret), nil
}

func validateToken(token string, secret []byte, now time.Time) (session, bool) {
	payloadB64, signature, ok := strings.Cut(token, ".")
	if !ok || !hmac.Equal([]byte(sign(payloadB64, secret)), []byte(signature)) {
		return session{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return session{}, false
	}
	var s session
	if err := json.Unmarshal(payload, &s); err != nil || s.Username == "" {
		return session{}, false
	}
	if s.ID == "" && now.After(legacyUntil) || s.Exp != 0 && now.Unix() >= s.Exp {
		return session{}, false
	}
	return s, true
}

func sign(payloadB64 string, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(payloadB64))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// sessions devolve todas as sessoes ainda validas que o pedido traz: o browser
// pode ter os dois nomes de cookie, cada um com a sua.
func sessions(r *http.Request, admin *Administrator) []session {
	var valid []session
	for _, name := range []string{secureCookieName, sessionCookieName} {
		if cookie, err := r.Cookie(name); err == nil {
			if s, ok := validateToken(cookie.Value, admin.secret(), time.Now()); ok && !admin.ended(s.ID) && !admin.legacyClosed(r, s) {
				valid = append(valid, s)
			}
		}
	}
	return valid
}

// current e a sessao do pedido, se ainda valer.
func current(r *http.Request, admin *Administrator) (session, bool) {
	if valid := sessions(r, admin); len(valid) > 0 {
		return valid[0], true
	}
	return session{}, false
}

// legacyClosed: com o segundo passo ligado, um token antigo (sem identificador,
// igual em todas as sessoes) deixa de servir; quem o tem volta a entrar.
func (a *Administrator) legacyClosed(r *http.Request, s session) bool {
	if s.ID != "" || a.step == nil {
		return false
	}
	state, err := a.step.State(r.Context())
	return err != nil || state.Enabled()
}

func SessionUser(r *http.Request, admin *Administrator) (string, bool) {
	s, ok := current(r, admin)
	return s.Username, ok
}

// SessionID e o identificador da sessao do pedido; vazio se nao valer ou se for
// um token antigo, que nao se consegue terminar.
func SessionID(r *http.Request, admin *Administrator) string {
	s, _ := current(r, admin)
	return s.ID
}

// RequireSession protege as rotas de negocio - so libera a requisicao se o
// cookie de sessao emitido em /api/auth/login for valido.
func RequireSession(admin *Administrator, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := SessionUser(r, admin); !ok {
			http.Error(w, "nao autenticado", http.StatusUnauthorized)
			return
		}
		if foreignOrder(r) {
			http.Error(w, "pedido vindo de outro site", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
