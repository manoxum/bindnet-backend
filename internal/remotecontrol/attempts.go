package remotecontrol

// Tentativas erradas do PIN e da senha: o dono deste computador pode repo-las sem esperar pelo fim do
// bloqueio. So pela sessao do painel daqui; nenhuma rota entre nos chega a isto.

import (
	"context"
	"net/http"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
)

// errStillHere: quem esta a mexer neste computador nao pode ser quem repoe as suas tentativas.
var errStillHere = refusal{http.StatusConflict, "este nó está a controlar este computador; termine a sessão antes de repor as tentativas"}

// ResetAttempts levanta o bloqueio de um no e devolve-lhe as tentativas.
func (s *Service) ResetAttempts(ctx context.Context, id string) (Node, error) {
	e, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	node := newNode(e.pairing, e.grant, time.Now())
	if node.State == StateActive && node.Mode != ModeSend {
		return Node{}, errStillHere
	}
	s.guard.Lock()
	defer s.guard.Unlock()
	if _, err := s.db.ExecContext(ctx, `UPDATE mesh_remote_password SET failures = 0, locked_until = NULL WHERE pairing_id = $1::uuid`, id); err != nil {
		return Node{}, err
	}
	s.wake()
	return node, nil
}

func registerAttempts(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	mux.HandleFunc("POST /api/remote-control/nodes/{id}/password/reset", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		node, err := s.ResetAttempts(r.Context(), r.PathValue("id"))
		if err == nil {
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "remote_control_password_attempts_reset", user, map[string]any{"section": "remote-control", "id": node.ID})
		}
		reply(w, node, err)
	}))
}
