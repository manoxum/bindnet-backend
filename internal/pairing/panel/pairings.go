package panel

import (
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/meet"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/respond"
)

func registerPairingRoutes(mux *http.ServeMux, admin *auth.Administrator, e *engine.Engine, record recorder) {
	mux.HandleFunc("GET /api/mesh/pairings", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		views, err := e.Node.List(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for i := range views {
			if views[i].State == model.StatePendingIn {
				views[i].PeerWish = e.Node.Wishes.Of(views[i].ID)
			}
		}
		respond.JSON(w, http.StatusOK, views)
	}))
	mux.HandleFunc("POST /api/mesh/pairings", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Address  string   `json:"address"`
			Channels []string `json:"channels"`
			model.Terms
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&input); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if netaddr.P2PAddress(netaddr.NormalizeChannel(input.Address)) {
			found, err := e.Meet.Start(r.Context(), input.Address, input.Terms)
			if err != nil {
				respond.Error(w, err)
				return
			}
			record(r, "mesh_meeting_started", found.ID)
			respond.JSON(w, http.StatusAccepted, map[string]any{"meeting": found})
			return
		}
		var p model.Pairing
		var err error
		if id, ok := bindnetid.Parse(input.Address); ok {
			var found *meet.View
			if p, found, err = issueByID(r.Context(), e, id, input.Terms); err == nil && found != nil {
				record(r, "mesh_meeting_started", found.ID)
				respond.JSON(w, http.StatusAccepted, map[string]any{"meeting": found})
				return
			}
		} else {
			p, err = e.Actions.Issue(r.Context(), input.Address, input.Channels, input.Terms)
		}
		if err != nil {
			respond.Error(w, err)
			return
		}
		record(r, "mesh_pairing_requested", p.ID)
		respond.JSON(w, http.StatusCreated, p.Public(p.CreatedAt))
	}))
	mux.HandleFunc("POST /api/mesh/pairings/{id}/accept", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var terms model.Terms
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&terms); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		p, err := e.Actions.Accept(r.Context(), r.PathValue("id"), terms)
		if err != nil {
			respond.Error(w, err)
			return
		}
		record(r, "mesh_pairing_accepted", p.ID)
		respond.JSON(w, http.StatusOK, p.Public(p.UpdatedAt))
	}))
	// A pessoa comparou o codigo com o do outro lado e e o mesmo. Se nao for, usa-se
	// POST /{id}/end, que cancela nos dois.
	mux.HandleFunc("POST /api/mesh/pairings/{id}/confirm", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		p, err := e.Actions.Confirm(r.Context(), r.PathValue("id"))
		if err != nil {
			respond.Error(w, err)
			return
		}
		record(r, "mesh_pairing_confirmed", p.ID)
		respond.JSON(w, http.StatusOK, p.Public(p.UpdatedAt))
	}))
}
