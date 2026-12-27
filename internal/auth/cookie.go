package auth

import (
	"net/http"
	"time"
)

const (
	sessionCookieName = "bindnet_session"
	// O browser so aceita e envia este nome por HTTPS: quem escuta a rede nunca
	// o ve. Tem nome proprio para nao impedir quem ainda entra por HTTP.
	secureCookieName = "__Host-bindnet_session"
)

func overTLS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// OverTLS diz se quem fez o pedido chegou por HTTPS (visto pelo nginx de borda).
func OverTLS(r *http.Request) bool { return overTLS(r) }

// setSessionCookie guarda a sessao no browser. O programa de computador (sem
// Sec-Fetch-Site) le o nome antigo.
func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	name, secure := sessionCookieName, overTLS(r)
	if secure && r.Header.Get("Sec-Fetch-Site") != "" {
		name = secureCookieName
		if _, err := r.Cookie(sessionCookieName); err == nil {
			dropCookie(w, sessionCookieName, secure)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    token,
		Path:     "/",
		Secure:   secure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionLifetime.Seconds()),
		Expires:  time.Now().Add(sessionLifetime),
	})
}

func dropCookie(w http.ResponseWriter, name string, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Secure: secure, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// dropSessionCookies tira do browser os nomes que ele enviou.
func dropSessionCookies(w http.ResponseWriter, r *http.Request) {
	for _, name := range []string{secureCookieName, sessionCookieName} {
		if _, err := r.Cookie(name); err == nil {
			dropCookie(w, name, overTLS(r))
		}
	}
}
