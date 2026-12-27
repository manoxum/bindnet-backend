package remotecontrol

import (
	"context"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// SetMedia guarda por que meios cada sessao e aceite. Vale na hora, tambem para
// o que esta aberto, e pode escolher-se com o emparelhamento ainda por aceitar.
func (s *Service) SetMedia(ctx context.Context, id string, rules media.Rules) (media.Rules, pairing.Pairing, error) {
	if err := rules.Clean(); err != nil {
		return rules, pairing.Pairing{}, err
	}
	e, err := s.find(ctx, id)
	if err != nil {
		return rules, pairing.Pairing{}, err
	}
	if err := media.Save(ctx, s.db, id, rules); err != nil {
		return rules, pairing.Pairing{}, err
	}
	s.wake()
	return rules, e.pairing, nil
}

func registerMedia(mux *http.ServeMux, admin *auth.Administrator, s *Service, pairings *pairing.Service, aud *audit.Client) {
	const path = "/api/remote-control/nodes/{id}/media"
	mux.HandleFunc("GET "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		e, err := s.find(r.Context(), r.PathValue("id"))
		reply(w, e.grant.Media, err)
	}))
	mux.HandleFunc("PUT "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body media.Rules
		if !decode(w, r, &body) {
			return
		}
		rules, p, err := s.SetMedia(r.Context(), r.PathValue("id"), body)
		if err == nil {
			pairings.MediaChanged(p)
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "mesh_session_media", user, map[string]any{"section": "remote-control", "id": p.ID, "services": rules.Services, "control": rules.Control, "display": rules.Display})
		}
		reply(w, rules, err)
	}))
}
