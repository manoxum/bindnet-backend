package remotecontrol

import (
	"context"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
)

// level e o que um canal pelo gateway com um no pode fazer agora: abrir (para
// apresentar os dois) e levar dados de uma sessao.
type level struct{ open, data bool }

func (l *level) allow(accepted []string) {
	l.data = l.data || slices.Contains(accepted, media.Gateway)
	l.open = l.open || l.data || slices.Contains(accepted, media.P2P)
}

// levelOf junta as sessoes ativas de controle e de ecra externo e, num celular,
// os servicos quando aceitam a internet direta (so com o gateway vao pelo nginx).
func levelOf(control, display entry, now time.Time) level {
	found := level{}
	for _, kind := range []struct {
		e        entry
		accepted []string
	}{{control, control.grant.reach().Control}, {display, display.grant.reach().Display}} {
		if kind.e.pairing.ID != "" && newNode(kind.e.pairing, kind.e.grant, now).State == StateActive {
			found.allow(kind.accepted)
		}
	}
	p, services := control.pairing, control.grant.Media.Services
	if p.Mobile && p.SharedKey != "" && p.Live(now) && slices.Contains(services, media.P2P) {
		found.allow(services)
	}
	return found
}

func (s *Service) presentation(ctx context.Context, id string) level {
	control, err := s.find(ctx, id)
	if err != nil {
		return level{}
	}
	display, err := s.display.find(ctx, id)
	if err != nil {
		return level{}
	}
	return levelOf(control, display, time.Now())
}
