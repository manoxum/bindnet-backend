// Package panel e a API do painel para a repartilha A->B->C.
package panel

import (
	"encoding/json"
	"net/http"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/meshrelay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/respond"
)

// RegisterRoutes regista as rotas (com sessao): ver, escolher e parar os repasses.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, pairings *pairing.Service, relay *meshrelay.Relay, aud *audit.Client) {
	record := func(r *http.Request, event, id, service string) {
		user, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), event, user, map[string]any{"section": "mesh-pairing", "id": id, "service": service})
	}
	mux.HandleFunc("GET /api/mesh/relays", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		view, err := overview(r.Context(), pairings, relay)
		if err != nil {
			respond.Error(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, view)
	}))
	mux.HandleFunc("PUT /api/mesh/pairings/{id}/relay", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Services []pairing.RelayChoice `json:"services"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&input); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := pairings.SetRelay(r.Context(), r.PathValue("id"), input.Services); err != nil {
			respond.Error(w, err)
			return
		}
		record(r, "mesh_relay_updated", r.PathValue("id"), "")
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("DELETE /api/mesh/pairings/{id}/relay", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		id, service := r.PathValue("id"), r.URL.Query().Get("service")
		if err := pairings.StopRelay(r.Context(), id, service); err != nil {
			respond.Error(w, err)
			return
		}
		record(r, "mesh_relay_stopped", id, service)
		w.WriteHeader(http.StatusNoContent)
	}))
}

// Overview e a repartilha vista deste no, nos seus tres papeis.
type Overview struct {
	// Offers: o que este no repassa (B). Choices: o que podia repassar.
	Offers  []OfferView           `json:"offers"`
	Choices []pairing.RelayChoice `json:"choices"`
	// Received: o que chega a este no por intermedio de outro (A).
	Received []ReceivedView `json:"received"`
	// Targets: quem usa os servicos deste no por intermedio de outro (C).
	Targets []TargetView `json:"targets"`
}

// OfferView e um repasse deste no a um par.
type OfferView struct {
	PairingID        string `json:"pairingId"`
	To               string `json:"to"`
	Service          string `json:"service"`
	Owner            string `json:"owner"`
	OwnerFingerprint string `json:"ownerFingerprint"`
	// Reason: porque esta parado; vazio = a repassar.
	Reason string          `json:"reason,omitempty"`
	Usage  meshrelay.Usage `json:"usage"`
}

// ReceivedView e um servico de Owner que chega por Via.
type ReceivedView struct {
	Service      string `json:"service"`
	Owner        string `json:"owner"`
	Via          string `json:"via"`
	ViaPairingID string `json:"viaPairingId"`
	// Unused: porque nao e este o caminho usado; vazio = e.
	Unused string `json:"unused,omitempty"`
}

// TargetView e um no que usa um servico deste por Via.
type TargetView struct {
	Service      string    `json:"service"`
	Node         string    `json:"node"`
	Via          string    `json:"via"`
	ViaPairingID string    `json:"viaPairingId"`
	Requests     int64     `json:"requests"`
	LastAt       time.Time `json:"lastAt,omitzero"`
}
