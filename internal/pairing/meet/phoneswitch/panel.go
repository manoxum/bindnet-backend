package phoneswitch

import (
	"context"
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/auth"
)

// registerPanel e a decisao do dono, celular a celular (GET/PUT, com sessao).
func (s *service) registerPanel(mux *http.ServeMux, admin *auth.Administrator) {
	const panel = "/api/mesh/pairings/{id}/find-by-id"
	answer := func(w http.ResponseWriter, allowed bool, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"allowed": allowed})
	}
	mux.HandleFunc("GET "+panel, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		allowed, err := s.store.Allowed(r.Context(), r.PathValue("id"))
		answer(w, allowed, err)
	}))
	mux.HandleFunc("PUT "+panel, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Allow bool `json:"allow"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&input) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		id := r.PathValue("id")
		if p, live := s.pairings.MobileLive(r.Context(), id); !live && (input.Allow || p.ID == "") {
			http.Error(w, "este celular não está emparelhado (ou a malha está desligada)", http.StatusConflict)
			return
		}
		err := s.store.Allow(r.Context(), id, input.Allow)
		if err == nil {
			user, _ := auth.SessionUser(r, admin)
			s.record(context.WithoutCancel(r.Context()), "mobile_find_by_id_decided", user, map[string]any{"section": "mesh-pairing", "id": id, "allow": input.Allow})
		}
		answer(w, input.Allow, err)
	}))
}
