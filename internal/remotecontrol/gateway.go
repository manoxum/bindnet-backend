package remotecontrol

// O canal entre os dois agentes pelo gateway de um dos nos: bytes ja cifrados,
// que o backend nao consegue ler. Com o meio «gateway» aceite leva a sessao; so
// com a internet direta («p2p») serve para os apresentar, e o agente e o app
// nao deixam passar mais nada (docs/SoT/remote-control.md).

import (
	"context"
	"io"
	"log"
	"net/http"
	"strings"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
)

func registerGateway(mux *http.ServeMux, s *Service, pairings *pairing.Service) {
	mux.HandleFunc("GET /api/mesh/pairing/{id}/agent", func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedLive(r, r.PathValue("id"), nil)
		switch {
		case err != nil:
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		case !strings.EqualFold(r.Header.Get("Upgrade"), agentlink.Upgrade):
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		case !s.presentation(r.Context(), p.ID).open:
			http.Error(w, "este computador não aceita esta sessão pela internet", http.StatusForbidden)
			return
		}
		agent, err := agentlink.Dial(r.Context(), agentlink.Answer)
		if err != nil {
			http.Error(w, "o programa Bindnet não está aberto neste computador", http.StatusBadGateway)
			return
		}
		defer agent.Close()
		peer, err := agentlink.Switch(w)
		if err != nil {
			log.Printf("[backend] sessao pelo gateway com %s: %v", p.PeerName, err)
			return
		}
		s.carry(context.Background(), p.ID, "in", agent, peer)
	})
}

// carry leva os bytes ate um lado fechar, o canal deixar de ser aceite, ou o
// que ele pode levar mudar (assim volta a abrir de novo).
func (s *Service) carry(ctx context.Context, id, way string, agent, peer io.ReadWriteCloser) {
	opened := s.presentation(ctx, id)
	s.bridges.Carry(ctx, id+way, agent, peer, func(ctx context.Context) bool {
		now := s.presentation(ctx, id)
		return now.open && now == opened
	})
}
