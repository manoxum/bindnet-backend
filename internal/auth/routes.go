package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"bindnet/backend/internal/auth/device"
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
	limiter, known := &loginLimiter{}, &device.Known{}
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var c credentials
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&c); err != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		// Um browser que ja entrou aqui tem conta propria: a global pode estar gasta por outros.
		wait, ok, familiar := known.Reserve(r, admin.secret(), time.Now())
		if !familiar {
			wait, ok = limiter.reserve(time.Now())
		}
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			http.Error(w, "muitas tentativas de login; aguarde um minuto e tente de novo", http.StatusTooManyRequests)
			return
		}
		if c.Username != admin.Username || !admin.validPassword(c.Password) {
			http.Error(w, "usuario ou senha invalidos", http.StatusUnauthorized)
			return
		}
		if !familiar {
			limiter.reset()
		}
		opened, err := newSession(admin.Username)
		if err == nil {
			err = renew(w, r, admin, opened)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		known.Remember(w, r, admin.secret(), overTLS(r))
		aud.Record(r.Context(), "login", admin.Username, nil)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		leaving, _ := current(r, admin)
		// Os dois nomes de cookie podem trazer sessoes diferentes: saem todas.
		for _, s := range sessions(r, admin) {
			if err := admin.end(s); err != nil {
				log.Printf("[backend] a sessao terminada nao ficou guardada: %v", err)
			}
		}
		dropSessionCookies(w, r)
		aud.Record(r.Context(), "logout", leaving.Username, nil)
		w.WriteHeader(http.StatusNoContent)
	})

	// Termina todas as sessoes, em todos os dispositivos, menos esta: quem carrega
	// no botao continua dentro, com uma sessao nova.
	mux.HandleFunc("POST /api/auth/sessions/end", RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		err := admin.endAll()
		var kept session
		if err == nil {
			kept, err = newSession(admin.Username)
		}
		if err == nil {
			dropSessionCookies(w, r)
			err = renew(w, r, admin, kept)
		}
		if err != nil {
			http.Error(w, "falha ao terminar as sessões", http.StatusInternalServerError)
			return
		}
		// O segredo mudou: este browser continua conhecido, os outros deixam de o ser.
		known.Remember(w, r, admin.secret(), overTLS(r))
		aud.Record(r.Context(), "sessions_ended", admin.Username, nil)
		w.WriteHeader(http.StatusNoContent)
	}))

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
