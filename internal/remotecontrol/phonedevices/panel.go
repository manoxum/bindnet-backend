package phonedevices

// O que se faz deste computador: pedir, parar, retirar e mexer na camara. Autorizar,
// so no celular.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"

	"bindnet/backend/internal/remotecontrol/proof"
)

// agentGone: sem noticias ha mais do que isto, o programa nao esta aberto.
const agentGone = 30 * time.Second

// Device e um aparelho visto no painel.
type Device struct {
	Grant
	Wish Wish `json:"wish"`
	// Live e o que o agente conta (estado, tamanho, atraso); nulo sem ele.
	Live json.RawMessage `json:"live"`
}

// Phone e um celular com os seus aparelhos.
type Phone struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Camera     Device `json:"camera"`
	Microphone Device `json:"microphone"`
}

// View e tudo o que o painel mostra.
type View struct {
	Phones []Phone `json:"phones"`
	// Agent: o programa Bindnet esta aberto neste computador.
	Agent bool `json:"agent"`
	// Support diz como a camara e o micro aparecem aqui e o que falta; nulo se o
	// programa ainda nao o disse (ou e antigo).
	Support json.RawMessage `json:"support"`
}

func (s *Service) View(ctx context.Context) (View, error) {
	view := View{Phones: []Phone{}}
	pairings, err := s.peers.List(ctx)
	if err != nil {
		return view, err
	}
	grants, err := loadAll(ctx, s.db)
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if view.Agent = now.Sub(s.seenAt) < agentGone; view.Agent {
		view.Support = s.support
	}
	for _, p := range pairings {
		if !p.Mobile || !p.Live(now) {
			continue
		}
		device := func(name string) Device {
			at := slot{p.ID, name}
			found := Device{Grant: grants[at].at(now), Wish: s.turns[at].wish}
			if view.Agent {
				found.Live = s.seen[p.ID][name]
			}
			return found
		}
		view.Phones = append(view.Phones, Phone{p.ID, p.PeerName, device(Camera), device(Microphone)})
	}
	return view, nil
}

// Ask pede o aparelho: aparece no celular, e a pessoa decide la. Com a senha dele, o
// celular aceita sozinho.
func (s *Service) Ask(ctx context.Context, id, device string, minutes int, password string) (Grant, error) {
	if err := validMinutes(minutes); err != nil {
		return Grant{}, err
	}
	p, err := s.phone(ctx, id)
	if err != nil {
		return Grant{}, err
	}
	ask, proved := "", ""
	if password != "" {
		raw := make([]byte, 16)
		_, _ = rand.Read(raw)
		ask = hex.EncodeToString(raw)
		if proved, err = proof.Of(proof.Key(password, p.ID), p.SharedKey, device+":"+ask); err != nil {
			return Grant{}, err
		}
	}
	at := slot{id, device}
	s.mu.Lock()
	turn := s.turns[at]
	turn.ask, turn.proof = ask, proved
	s.turns[at] = turn
	s.mu.Unlock()
	return s.update(ctx, at, func(g *Grant, now time.Time) error {
		g.AskedAt, g.AskedMinutes = &now, minutes
		return nil
	})
}

// Stop para o uso, ou desiste do pedido. Uma autorizacao com prazo continua a valer.
func (s *Service) Stop(ctx context.Context, id, device string) (Grant, error) {
	at := slot{id, device}
	if _, err := s.phone(ctx, id); err != nil {
		return Grant{}, err
	}
	s.mu.Lock()
	turn := s.turns[at]
	turn.stop++
	s.turns[at] = turn
	s.mu.Unlock()
	return s.update(ctx, at, func(g *Grant, _ time.Time) error {
		g.AskedAt = nil
		return nil
	})
}

// End retira a autorizacao; a ligacao cai logo, porque a chave deixa de valer.
func (s *Service) End(ctx context.Context, id, device string) (Grant, error) {
	if _, err := s.phone(ctx, id); err != nil {
		return Grant{}, err
	}
	return s.update(ctx, slot{id, device}, func(g *Grant, now time.Time) error {
		if g.AskedAt = nil; g.State == StateActive {
			g.end()
		}
		return nil
	})
}

// Adjust pede outra qualidade a camara em uso, ou a proxima.
func (s *Service) Adjust(ctx context.Context, id string, wish Wish) (Wish, error) {
	if err := wish.valid(); err != nil {
		return Wish{}, err
	}
	if _, err := s.phone(ctx, id); err != nil {
		return Wish{}, err
	}
	at := slot{id, Camera}
	s.mu.Lock()
	turn := s.turns[at]
	turn.wish = Wish{Turn: turn.wish.Turn + 1, Quality: wish.Quality}
	s.turns[at] = turn
	s.mu.Unlock()
	s.wake()
	return turn.wish, nil
}
