package remotecontrol

// Ajustar um acordo ativo. Tirar acesso (o que se da ou o que se recebe) vale logo e
// sem perguntar; acrescentar e um pedido novo, que o outro lado tem de confirmar.

import (
	"context"
	"errors"
	"time"

	"bindnet/backend/internal/pairing"
)

// Adjust troca os termos do acordo ativo.
func (s *Service) Adjust(ctx context.Context, id string, terms Terms, password ...string) (Node, error) {
	terms = s.kind.adjust(terms)
	if err := terms.validate(); err != nil {
		return Node{}, err
	}
	e, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	node := newNode(e.pairing, e.grant, time.Now())
	// Entrar outra vez: com um segredo, ou para um acordo aberto com PIN deixar de ser so de perto.
	entering := len(password) > 0 && password[0] != "" || e.grant.Near && terms == e.grant.Terms
	switch {
	case node.State != StateActive:
		return Node{}, errors.New("não há uma sessão ativa de " + s.kind.label + " para ajustar")
	case terms == e.grant.Terms && !entering:
		return node, nil
	case entering || !terms.within(e.grant.Terms):
		return s.request(ctx, id, terms, true, password...)
	}
	var narrowed Grant
	node, err = s.update(ctx, id, func(p pairing.Pairing, g *Grant) error {
		if g.State != StateActive || g.ID != e.grant.ID || !terms.within(g.Terms) {
			return errChanged
		}
		g.narrow(terms, time.Now())
		g.Notice = !p.Mobile
		narrowed = *g
		return nil
	})
	if err != nil {
		return Node{}, err
	}
	if terms.Minutes == onceMinutes && e.grant.Minutes != onceMinutes {
		s.forgetUse(id) // o uso anterior nao gasta a sessao unica
	}
	if narrowed.Notice {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			s.sendNotice(ctx, e.pairing, narrowed)
		}()
	}
	return node, nil
}

// narrow estreita um acordo ativo: a chave fica, e o prazo so pode encurtar.
func (g *Grant) narrow(terms Terms, now time.Time) {
	if until := terms.expiry(now); until != nil && terms.Minutes != g.Minutes && (g.ExpiresAt == nil || until.Before(*g.ExpiresAt)) {
		g.ExpiresAt = until
	}
	g.Terms = terms
	g.Enabled = g.Enabled && terms.Mode != ModeReceive
}

// sendNotice avisa o outro no do fim ou da reducao do acordo; o que nao chegar repete-se.
func (s *Service) sendNotice(ctx context.Context, p pairing.Pairing, g Grant) {
	if g.State != StateActive {
		s.sendEnd(ctx, p, message{Action: "end", GrantID: g.ID})
		return
	}
	// Um no antigo recusa o aviso: a reducao vale na mesma deste lado.
	if err := s.send(ctx, p, message{Action: "narrow", GrantID: g.ID, Terms: g.Terms}); err != nil && pairing.PeerStatus(err) == 0 && !errors.Is(err, errTooOld) {
		return
	}
	_, _ = s.update(ctx, p.ID, func(_ pairing.Pairing, now *Grant) error {
		if now.ID != g.ID || now.State != StateActive || now.Terms != g.Terms {
			return errChanged
		}
		now.Notice = false
		return nil
	})
}
