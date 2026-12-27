package remotecontrol

import (
	"context"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
)

func validSpeed(percent int) error {
	if percent != 0 && (percent < minSpeed || percent > maxSpeed) {
		return errors.New("velocidade do ponteiro inválida")
	}
	return nil
}

// SetPointerSpeed guarda so a velocidade. Vale mesmo antes de haver acordo: ao
// emparelhar ja se escolhe, e fica a espera da primeira sessao.
func (s *Service) SetPointerSpeed(ctx context.Context, id string, percent int) (Node, error) {
	if err := validSpeed(percent); err != nil {
		return Node{}, err
	}
	return s.update(ctx, id, func(_ pairing.Pairing, g *Grant) error {
		g.PointerSpeed = percent
		return nil
	})
}

func registerSpeed(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	mux.HandleFunc("PUT /api/remote-control/nodes/{id}/pointer-speed", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			PointerSpeed int `json:"pointerSpeed"`
		}
		if !decode(w, r, &body) {
			return
		}
		node, err := s.SetPointerSpeed(r.Context(), r.PathValue("id"), body.PointerSpeed)
		if err == nil {
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "remote_control_speed", user, map[string]any{"section": "remote-control", "id": node.ID, "speed": body.PointerSpeed})
		}
		reply(w, node, err)
	}))
}
