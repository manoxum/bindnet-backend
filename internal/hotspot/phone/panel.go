package phone

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/auth"
)

// registerPanel e a decisao do dono, celular a celular (GET/PUT, com sessao).
func (s *service) registerPanel(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB) {
	const path = "/api/mesh/pairings/{id}/hotspot"
	answer := func(w http.ResponseWriter, allowed bool, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"allowed": allowed})
	}
	mux.HandleFunc("GET "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		allowed, err := loadGrant(r.Context(), db, r.PathValue("id"))
		answer(w, allowed, err)
	}))
	mux.HandleFunc("PUT "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Allow bool `json:"allow"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&input) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		id := r.PathValue("id")
		if p, live := s.pairings.MobileLive(r.Context(), id); !live && (input.Allow || p.ID == "") {
			http.Error(w, "este celular não está emparelhado (ou a malha está desligada)", http.StatusConflict)
			return
		}
		err := saveGrant(r.Context(), db, id, input.Allow)
		if err == nil {
			user, _ := auth.SessionUser(r, admin)
			s.record(context.WithoutCancel(r.Context()), "mobile_hotspot_decided", user, map[string]any{"section": "mesh-pairing", "id": id, "allow": input.Allow})
		}
		answer(w, input.Allow, err)
	}))
}
