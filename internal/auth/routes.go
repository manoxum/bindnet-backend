package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"
)

const maxLoginBody = 4 << 10

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type auditRecorder interface {
	Record(context.Context, string, string, map[string]any)
}

func RegisterRoutes(mux *http.ServeMux, admin *Administrator, aud auditRecorder) {
	limiter := &loginLimiter{}
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var c credentials
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&c); err != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		if wait, ok := limiter.reserve(time.Now()); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			http.Error(w, "muitas tentativas de login; aguarde um minuto e tente de novo", http.StatusTooManyRequests)
			return
		}
		if c.Username != admin.Username || !admin.validPassword(c.Password) {
			http.Error(w, "usuario ou senha invalidos", http.StatusUnauthorized)
			return
		}
		limiter.reset()
		opened, err := newSession(admin.Username)
		if err == nil {
			err = renew(w, r, admin, opened)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		aud.Record(r.Context(), "login", admin.Username, nil)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		leaving, _ := current(r, admin)
		dropSessionCookies(w, r)
		if err := admin.end(leaving); err != nil {
			log.Printf("[backend] a sessao terminada nao ficou guardada: %v", err)
		}
		aud.Record(r.Context(), "logout", leaving.Username, nil)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		visiting, ok := current(r, admin)
		if !ok {
			http.Error(w, "nao autenticado", http.StatusUnauthorized)
			return
		}
		// Renova o prazo e da identificador as sessoes antigas ainda validas.
		var err error
		if visiting.ID == "" {
			visiting, err = newSession(visiting.Username)
		}
		if err == nil {
			err = renew(w, r, admin, visiting)
		}
		if err != nil {
			http.Error(w, "falha ao renovar sessao", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"username": visiting.Username})
	})
}

// renew volta a dar a sessao ao browser, com o prazo a contar de agora.
func renew(w http.ResponseWriter, r *http.Request, admin *Administrator, s session) error {
	token, err := issueToken(s, admin.secret())
	if err == nil {
		setSessionCookie(w, r, token)
	}
	return err
}
