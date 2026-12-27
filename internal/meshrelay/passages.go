package meshrelay

import (
	"context"
	"errors"
	"net/url"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/pairing"
)

// maxPerPeer limita os pedidos em curso de um par: um so nao pode prender o
// backend, que serve tambem o painel e o emparelhamento.
const maxPerPeer = 256

// passage e um pedido repassado em curso.
type passage struct {
	grant  pairing.RelayGrant
	url    *url.URL
	cancel context.CancelFunc
	cut    atomic.Bool
}

// Usage e o uso de um servico repassado a um par desde o arranque do backend.
type Usage struct {
	Active   int       `json:"active"`
	Requests int64     `json:"requests"`
	LastAt   time.Time `json:"lastAt,omitzero"`
}

func usageKey(pairingID, service string) string { return pairingID + "|" + service }

func (s *Relay) enter(p *passage, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	mine := 0
	for other := range s.active {
		if other.grant.PairingID == p.grant.PairingID {
			mine++
		}
	}
	if mine >= maxPerPeer {
		return false
	}
	s.active[p] = struct{}{}
	key := usageKey(p.grant.PairingID, p.grant.Service)
	use := s.usage[key]
	s.usage[key] = Usage{Active: use.Active + 1, Requests: use.Requests + 1, LastAt: now}
	return true
}

func (s *Relay) leave(p *passage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, p)
	key := usageKey(p.grant.PairingID, p.grant.Service)
	use := s.usage[key]
	use.Active--
	s.usage[key] = use
}

// Usage devolve o uso de um servico repassado a um par.
func (s *Relay) Usage(pairingID, service string) Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usage[usageKey(pairingID, service)]
}

// Recheck volta a conferir os pedidos em curso e corta os que ja nao podem
// seguir. Sem resposta da base nada se corta: o ciclo seguinte volta a tentar.
func (s *Relay) Recheck(ctx context.Context) {
	s.mu.Lock()
	running := make([]*passage, 0, len(s.active))
	for p := range s.active {
		running = append(running, p)
	}
	s.mu.Unlock()
	verdicts := map[string]bool{}
	for _, p := range running {
		key := p.grant.PairingID + "|" + p.grant.OwnerFingerprint + "|" + p.grant.Host + "|" + p.grant.Medium()
		denied, known := verdicts[key]
		if !known {
			_, err := s.pairings.RenewRelay(ctx, p.grant)
			var refusal *pairing.RelayRefusal
			denied = errors.As(err, &refusal)
			verdicts[key] = denied
		}
		if denied {
			p.cut.Store(true)
			p.cancel()
		}
	}
}

// Run confere os pedidos em curso periodicamente: apanha as validades que
// acabam sozinhas. As mudancas chamam Recheck logo (ver AfterChange).
func (s *Relay) Run(ctx context.Context, interval time.Duration) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
			s.Recheck(ctx)
		}
	}
}
