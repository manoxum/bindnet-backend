package meshdirect

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strings"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
)

// registerSealed atende quem chega pelo gateway: um pedido assinado que muda de
// protocolo e passa a ser um fio de bytes ate ao canal direto deste no. O TLS dos
// dois nos vai por dentro; o servidor do gateway ve quem liga, quando e quanto, e
// nada do que se diz. Cada pedido la dentro e autorizado como outro qualquer, e
// conta como vindo do gateway (ver ways.Tunnels).
func (s *Service) registerSealed(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mesh/pairing/{id}"+pairing.SealedSuffix, func(w http.ResponseWriter, r *http.Request) {
		p, err := s.pairings.SignedLive(r, r.PathValue("id"), nil)
		switch {
		case err != nil:
			s.pairings.RefuseEnded(w, r, r.PathValue("id"), http.StatusUnauthorized)
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		case !strings.EqualFold(r.Header.Get("Upgrade"), pairing.SealedUpgrade):
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		tunnels := s.pairings.Tunnels()
		edge, err := tunnels.Join(r.Context(), p.ID)
		if err != nil {
			log.Printf("[backend] gateway: o nginx deste computador nao respondeu: %v", err)
			http.Error(w, "este Bindnet não consegue atender agora", http.StatusBadGateway)
			return
		}
		if edge == nil {
			http.Error(w, "ligações a mais deste Bindnet", http.StatusTooManyRequests)
			return
		}
		peer, err := agentlink.SwitchTo(w, pairing.SealedUpgrade)
		if err != nil {
			tunnels.Drop(edge)
			return
		}
		granted, _ := s.pairings.GrantedByGateway(r.Context(), p)
		tunnels.Carry(edge, peer, func(ctx context.Context) bool { return s.keeps(ctx, p.ID, granted) })
	})
}

// keeps diz se um fio pode continuar aberto. La dentro ha pedidos que este no ja nao
// ve; por isso, quando se retira um servico ou o gateway, fecha-se o fio inteiro. O
// outro no abre outro, e o que continua a poder passar passa por esse.
func (s *Service) keeps(ctx context.Context, id string, granted []string) bool {
	p, err := s.pairings.LiveByID(ctx, id)
	if err != nil {
		return false
	}
	now, err := s.pairings.GrantedByGateway(ctx, p)
	return err != nil || !slices.ContainsFunc(granted, func(name string) bool { return !slices.Contains(now, name) })
}
