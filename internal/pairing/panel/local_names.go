package panel

import (
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/respond"
)

func registerLocalNamesRoutes(mux *http.ServeMux, admin *auth.Administrator, e *engine.Engine, record recorder) {
	mux.HandleFunc("PUT /api/mesh/pairings/{id}/local-names", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Names []string `json:"names"`
			Auto  *bool    `json:"auto"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&input); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		p, err := e.Actions.UseLocalNames(r.Context(), r.PathValue("id"), input.Names, input.Auto)
		if err != nil {
			respond.Error(w, err)
			return
		}
		record(r, "mesh_pairing_local_names_updated", p.ID)
		respond.JSON(w, http.StatusOK, p.Public(p.UpdatedAt))
	}))
}
