package meshdirect

import (
	"context"
	"time"

	"bindnet/backend/internal/pairing"
)

// acceptedTTL poupa duas consultas a base por pedido; uma mudanca nos
// emparelhamentos ou nos meios esquece logo o que se sabia (Forget).
const acceptedTTL = 2 * time.Second

// Forget volta a perguntar que nos aceitam a internet direta.
func (s *Service) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readAt, s.pairs = time.Time{}, nil
}

// known devolve o emparelhamento vivo id, sem ler a base a cada pedido.
func (s *Service) known(ctx context.Context, id string) (pairing.Pairing, error) {
	now := time.Now()
	s.mu.Lock()
	one, ok := s.pairs[id]
	s.mu.Unlock()
	if ok && now.Sub(one.at) < acceptedTTL && one.p.Live(now) {
		return one.p, nil
	}
	p, err := s.pairings.LiveByID(ctx, id)
	if err != nil {
		return p, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairs == nil {
		s.pairs = map[string]kept{}
	}
	s.pairs[p.ID] = kept{p, now}
	return p, nil
}

// accepts: os dois nos aceitam os servicos por aqui.
func (s *Service) accepts(ctx context.Context, id string) bool {
	s.mu.Lock()
	known, fresh := s.accepted, time.Since(s.readAt) < acceptedTTL
	s.mu.Unlock()
	if fresh {
		return known[id]
	}
	started := time.Now()
	both, err := s.pairings.DirectServices(ctx)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accepted, s.readAt = both, started
	return both[id]
}

// usable: este par pode usar a internet direta (sem a CA dele nao se saberia
// quem responde).
func (s *Service) usable(ctx context.Context, p pairing.Pairing) bool {
	return !p.Mobile && p.PeerCA != "" && p.SharedKey != "" && s.accepts(ctx, p.ID)
}
