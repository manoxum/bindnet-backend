package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
)

type auditRecorder interface {
	Record(context.Context, string, string, map[string]any)
}

func RegisterRoutes(mux *http.ServeMux, admin *Administrator, aud auditRecorder) {
	registerLogin(mux, admin, aud)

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
