package phonedevices

// O uso, segundo o agente: e ele que recebe a imagem e o som.

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

const (
	stateOn = "on"
	// onceGrace: uma falha curta da rede nao gasta uma autorizacao de uma so vez.
	onceGrace = time.Minute
)

type use struct {
	started bool
	alive   time.Time // ultima vez que esteve no ar
}

// Observe recebe cada estado do agente.
func (s *Service) Observe(status json.RawMessage, now time.Time) {
	var told struct {
		Cards   map[string]map[string]json.RawMessage `json:"cards"`
		Support json.RawMessage                       `json:"cardSupport"`
	}
	if json.Unmarshal(status, &told) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen, s.support, s.seenAt = told.Cards, told.Support, now
	for id, found := range told.Cards {
		for device, raw := range found {
			var card struct {
				State string `json:"state"`
			}
			if known(device) && json.Unmarshal(raw, &card) == nil && card.State == stateOn {
				s.uses[slot{id, device}] = use{started: true, alive: now}
			}
		}
	}
}

// RunLoop acaba as autorizacoes de uma so vez que ja serviram.
func (s *Service) RunLoop(ctx context.Context, interval time.Duration) {
	for {
		s.settle(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (s *Service) settle(ctx context.Context, now time.Time) {
	grants, err := loadAll(ctx, s.db)
	if err != nil {
		return
	}
	for at, g := range grants {
		if g.State != StateActive || g.Minutes != onceMinutes {
			continue
		}
		s.mu.Lock()
		seen := s.uses[at]
		if g.StartedAt != nil && seen.alive.IsZero() {
			// O servidor reiniciou a meio: da-lhe o mesmo tempo para voltar a aparecer.
			seen.alive = now
			s.uses[at] = seen
		}
		s.mu.Unlock()
		starts := g.StartedAt == nil && seen.started
		over := g.StartedAt != nil && now.Sub(seen.alive) > onceGrace
		unused := g.StartedAt == nil && !seen.started && (g.GrantedAt == nil || now.Sub(*g.GrantedAt) > unusedFor)
		if !starts && !over && !unused {
			continue
		}
		_, _ = s.update(ctx, at, func(current *Grant, _ time.Time) error {
			switch {
			case current.ID != g.ID || current.State != StateActive:
				return errGrant
			case starts:
				current.StartedAt = &now
			default:
				current.end()
			}
			return nil
		})
	}
}

// EndAll retira tudo o que estiver autorizado ou pedido («Encerrar tudo»).
func (s *Service) EndAll(ctx context.Context) (int, error) {
	grants, err := loadAll(ctx, s.db)
	ended, now := 0, time.Now()
	for at, g := range grants {
		if g = g.at(now); g.State != StateActive && !g.Asked {
			continue
		}
		_, failure := s.update(ctx, at, func(g *Grant, _ time.Time) error {
			g.end()
			return nil
		})
		if err = errors.Join(err, failure); failure == nil {
			ended++
		}
	}
	return ended, err
}
