package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"bindnet/backend/internal/auth/device"
)

type auditRecorder interface {
	Record(context.Context, string, string, map[string]any)
}

func RegisterRoutes(mux *http.ServeMux, admin *Administrator, aud auditRecorder) {
	known := &device.Known{}
	admin.known = known
	registerLogin(mux, admin, known, aud)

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
		if err := keepOnlyThis(w, r, admin, known); err != nil {
			http.Error(w, "falha ao terminar as sessões", http.StatusInternalServerError)
			return
		}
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

// keepOnlyThis termina todas as sessoes e da uma nova a quem fez o pedido.
func keepOnlyThis(w http.ResponseWriter, r *http.Request, admin *Administrator, known *device.Known) error {
	err := admin.endAll()
	var kept session
	if err == nil {
		kept, err = newSession(admin.Username)
	}
	if err == nil {
		dropSessionCookies(w, r)
		err = renew(w, r, admin, kept)
	}
	if err == nil && known != nil {
		// O segredo mudou: este browser continua conhecido, os outros deixam de o ser.
		known.Remember(w, r, admin.secret(), overTLS(r))
	}
	return err
}
