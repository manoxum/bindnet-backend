package remotecontrol

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
)

// message e o que os dois nos trocam em POST /{id}/control (assinado). Mode e
// sempre visto de quem envia.
type message struct {
	Action  string `json:"action"` // request | accept | narrow | end
	GrantID string `json:"grantId"`
	Terms
	// Proof so vai num pedido com senha; um Bindnet antigo ignora-a e pergunta ao
	// dono. OldProof e a de um no antigo, que se podia adivinhar fora de linha:
	// nunca se envia nem se aceita.
	Proof    string `json:"passwordProof,omitempty"`
	OldProof string `json:"proof,omitempty"`
	// Paired: o celular repete o que a pessoa escolheu ao emparelhar. Quem aceitou aqui
	// ja o viu e decidiu, por isso nunca se volta a perguntar.
	Paired bool `json:"paired,omitempty"`
	// Replaces: o pedido altera este acordo, que quem pede mantem ate haver resposta.
	Replaces string `json:"replaces,omitempty"`
	// Near: ao aceitar, o celular diz que entrou por PIN.
	Near bool `json:"near,omitempty"`
	// Reason: ao acabar, porque e que o PIN ou a senha nao abriram (ver refusals).
	Reason string `json:"reason,omitempty"`
	declared
	near bool // veio de perto: um PIN serve
}

// accepted e a resposta a um pedido com a senha certa.
type accepted struct {
	Accepted bool `json:"accepted"`
	Near     bool `json:"near,omitempty"`
	Terms
	// Kept: o outro guardou o acordo em vigor e registou a proposta a parte.
	Kept bool `json:"kept,omitempty"`
}

var errTooOld = errors.New("o outro Bindnet ainda não tem esta sessão; atualize-o")

func (s *Service) send(ctx context.Context, p pairing.Pairing, m message, out ...*accepted) error {
	var reply any
	if len(out) > 0 {
		reply = out[0]
	}
	if m.Action != "request" { // aceitar ou acabar duas vezes da o mesmo; pedir, nao
		ctx = pairing.Repeatable(ctx)
	}
	err := s.peers.CallPeer(ctx, p, http.MethodPost, "/"+p.ID+"/"+s.kind.peer, m, reply)
	if pairing.PeerStatus(err) == http.StatusNotFound {
		return errTooOld
	}
	return err
}

func newGrantID() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// Request pede o controle. Com o emparelhamento ainda por aceitar fica
// planeado; um celular nao recebe ligacoes: ve o pedido quando pergunta e responde
// depois. Com a senha certa do outro no fica ativo sem ninguem aceitar.
func (s *Service) Request(ctx context.Context, id string, terms Terms, password ...string) (Node, error) {
	return s.request(ctx, id, terms, false, password...)
}

// request com replace pede outros termos por cima de um acordo ativo, que acaba quando o
// pedido segue: o outro lado volta a decidir. Se o pedido nao chegar, o acordo fica.
func (s *Service) request(ctx context.Context, id string, terms Terms, replace bool, password ...string) (Node, error) {
	terms = s.kind.adjust(terms)
	if err := terms.validate(); err != nil {
		return Node{}, err
	}
	e, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	now := time.Now()
	switch state := newNode(e.pairing, e.grant, now).State; {
	case state == StateActive && !replace:
		return Node{}, errors.New("já há uma sessão ativa de " + s.kind.label + "; encerre-a primeiro")
	case state == StatePendingIn && (len(password) == 0 || password[0] == ""):
		return Node{}, errors.New("este nó já pediu esta sessão: responda a esse pedido")
	}
	grantID, next, near := newGrantID(), StatePendingOut, false
	secret := ""
	if len(password) > 0 && password[0] != "" {
		secret = password[0]
	}
	switch {
	case secret == "":
	case s.kind == Control && terms.Mode == ModeReceive:
		return Node{}, errors.New("a senha só dá acesso para controlar o outro computador")
	case !e.pairing.Live(now):
		return Node{}, errors.New("o emparelhamento ainda não foi aceite: a senha não chega para isso")
	}
	proved, kept := "", false
	if secret != "" {
		if proved, err = proof.Of(proof.Key(secret, e.pairing.ID), e.pairing.SharedKey, grantID); err != nil {
			return Node{}, err
		}
	}
	switch {
	case waits(e.pairing):
		next = StatePlanned
	case !e.pairing.Live(now):
		return Node{}, pairing.ErrNotLive
	case e.pairing.Mobile:
		o := offered{grant: grantID, proof: proved}
		if replace {
			o.before = &e.grant
		}
		s.offer(id, o)
	default:
		m, answer := message{Action: "request", GrantID: grantID, Terms: terms, Proof: proved}, &accepted{}
		if replace && newNode(e.pairing, e.grant, now).State == StateActive {
			m.Replaces = e.grant.ID
		}
		s.declare(ctx, &m, secret)
		if err := s.send(ctx, e.pairing, m, answer); err != nil {
			return Node{}, err
		}
		kept = answer.Kept && !answer.Accepted
		if answer.Accepted {
			// O outro pode ter dado menos (sem ecra).
			if given := s.kind.adjust(answer.Terms.reversed()); given.validate() == nil && given.within(terms) {
				terms, next, near = given, StateActive, answer.Near
			}
		}
	}
	if kept {
		asked := &Proposal{GrantID: grantID, Terms: terms, At: time.Now()}
		node, err := s.update(ctx, id, func(_ pairing.Pairing, g *Grant) error {
			if g.ID != e.grant.ID || g.State != StateActive {
				return errChanged
			}
			return s.keep(ctx, id, func(all *proposals) { all.Sent = asked })
		})
		node.Sent = asked
		return node, err
	}
	return s.update(ctx, id, func(_ pairing.Pairing, g *Grant) error {
		// Entretanto o outro lado pode ter pedido tambem.
		if e.grant.State == StatePlanned && g.State != StatePlanned {
			return errChanged
		}
		g.ID = grantID
		if next == StateActive {
			g.activate(terms, "right", time.Now())
			g.Near = near
			return nil
		}
		g.State, g.Terms, g.ExpiresAt, g.Notice, g.Enabled, g.Near = next, terms, nil, false, false, false
		return nil
	})
}

// Accept aceita o pedido recebido; os termos so podem estreita-lo.
func (s *Service) Accept(ctx context.Context, id string, terms Terms) (Node, error) {
	terms = s.kind.adjust(terms)
	e, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	if e.grant.State == StateActive {
		found, err := s.proposals(ctx, id)
		if err != nil {
			return Node{}, err
		}
		if found.Received != nil && terms.validate() == nil && e.pairing.Live(time.Now()) {
			return s.acceptChange(ctx, e, *found.Received, terms)
		}
	}
	switch {
	case terms.validate() != nil:
		return Node{}, terms.validate()
	case (e.grant.State != StatePendingIn && e.grant.State != StateCrossed) || !e.pairing.Live(time.Now()):
		return Node{}, errors.New("já não há pedido de controle deste nó")
	case !terms.within(e.grant.Terms):
		return Node{}, errors.New("só pode aceitar o que foi pedido, ou menos")
	}
	if !e.pairing.Mobile {
		answer := message{Action: "accept", GrantID: e.grant.ID, Terms: terms}
		if err := s.send(ctx, e.pairing, answer); err != nil {
			return Node{}, err
		}
	}
	return s.update(ctx, id, func(_ pairing.Pairing, g *Grant) error {
		if g.ID != e.grant.ID || g.State != e.grant.State {
			return errChanged
		}
		if g.State == StateCrossed {
			g.acceptCrossed(s.kind, terms, time.Now())
			return nil
		}
		g.activate(terms, "left", time.Now())
		g.ViewOnly = false
		return nil
	})
}

// End recusa, cancela ou encerra. Vale logo deste lado; se o aviso nao chegar
// ao outro, o ciclo repete-o.
func (s *Service) End(ctx context.Context, id string) (Node, error) {
	var ended message
	var p pairing.Pairing
	node, err := s.update(ctx, id, func(current pairing.Pairing, g *Grant) error {
		p, ended = current, message{Action: "end", GrantID: g.ID}
		if g.State == StateCrossed {
			g.refuseCrossed(s.kind)
			return nil
		}
		g.Notice = !p.Mobile && (g.State == StatePendingIn || g.State == StatePendingOut || g.State == StateActive)
		g.State, g.Enabled = endedState(g.State), false
		return nil
	})
	if err == nil && ended.GrantID != "" && !p.Mobile {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			s.sendEnd(ctx, p, ended)
		}()
	}
	return node, err
}

func endedState(state string) string {
	switch state {
	case StatePendingIn, StateDeclined:
		return StateDeclined
	case StateNone, StatePlanned:
		return StateNone
	}
	return StateEnded
}

func (s *Service) sendEnd(ctx context.Context, p pairing.Pairing, m message) {
	if err := s.send(ctx, p, m); err != nil && pairing.PeerStatus(err) == 0 && !errors.Is(err, errTooOld) {
		return
	}
	_, _ = s.update(ctx, p.ID, func(_ pairing.Pairing, g *Grant) error {
		if g.ID != m.GrantID {
			return errChanged
		}
		g.Notice = false
		return nil
	})
}

// RunLoop envia os pedidos planeados quando o emparelhamento e aceite e repete
// os avisos de fim que nao chegaram.
func (s *Service) RunLoop(ctx context.Context, interval time.Duration) {
	for {
		s.settle(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (s *Service) settle(ctx context.Context) {
	entries, err := s.load(ctx)
	if err != nil {
		return
	}
	valid := map[string]bool{}
	for _, e := range entries {
		valid[e.pairing.ID] = newNode(e.pairing, e.grant, time.Now()).State == StateActive
	}
	s.history.Keep(s.kind.peer, valid, time.Now())
	for _, e := range entries {
		if !e.pairing.Live(time.Now()) {
			continue
		}
		s.settleOnce(ctx, e, time.Now())
		callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		switch {
		case e.grant.State == StatePlanned:
			if _, err := s.Request(callCtx, e.pairing.ID, e.grant.Terms); errors.Is(err, errTooOld) {
				_, _ = s.End(callCtx, e.pairing.ID)
				s.peers.Notify("Sessão não pedida: "+s.kind.label, e.pairing.PeerName+": "+err.Error()+".", false)
			}
		case e.grant.Notice:
			s.sendNotice(callCtx, e.pairing, e.grant)
		}
		cancel()
	}
}
