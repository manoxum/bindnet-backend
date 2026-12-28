package panel

import (
	"net/http"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/respond"
)

// registerMeetingRoutes mostra como vai a procura de um «Endereço P2P» (comeca em POST
// /api/mesh/pairings) e deixa desistir dela.
func registerMeetingRoutes(mux *http.ServeMux, admin *auth.Administrator, e *engine.Engine) {
	mux.HandleFunc("GET /api/mesh/meetings/{id}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		found, ok := e.Meet.Meeting(r.PathValue("id"))
		if !ok {
			http.Error(w, "essa procura já não existe; volte a pedir", http.StatusNotFound)
			return
		}
		respond.JSON(w, http.StatusOK, found)
	}))
	mux.HandleFunc("DELETE /api/mesh/meetings/{id}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		e.Meet.Cancel(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	}))
}
