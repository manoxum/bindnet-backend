package remotecontrol

import (
	"context"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/crowd"
)

// SetViewOnly deixa um no so a ver, ou devolve-lhe o rato e o teclado, sem acabar
// a sessao. Fica escolhido para as sessoes seguintes: um no com senha nao o tira
// ao pedir outra; so aceitar um pedido a mao o repoe.
func (s *Service) SetViewOnly(ctx context.Context, id string, on bool) (Node, error) {
	return s.update(ctx, id, func(_ pairing.Pairing, g *Grant) error {
		g.ViewOnly = on
		return nil
	})
}

// registerGuests: o que quem e controlado decide sobre cada pessoa e sobre quantas cabem.
func registerGuests(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	mux.HandleFunc("PUT /api/remote-control/nodes/{id}/view-only", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ViewOnly bool `json:"viewOnly"`
		}
		if !decode(w, r, &body) {
			return
		}
		node, err := s.SetViewOnly(r.Context(), r.PathValue("id"), body.ViewOnly)
		if err == nil {
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "remote_control_view_only", user, map[string]any{"section": "remote-control", "id": node.ID, "viewOnly": body.ViewOnly})
		}
		reply(w, node, err)
	}))
	mux.HandleFunc("PUT /api/remote-control/guests", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		body := struct {
			Max int `json:"max"`
		}{-1}
		if !decode(w, r, &body) {
			return
		}
		err := crowd.SetLimit(r.Context(), s.db, body.Max)
		if err == nil {
			s.wake()
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "remote_control_guests", user, map[string]any{"section": "remote-control", "max": body.Max})
		}
		reply(w, body, err)
	}))
}
