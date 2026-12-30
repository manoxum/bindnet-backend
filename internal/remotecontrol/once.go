package remotecontrol

// «Apenas a proxima sessao»: o acordo vale ate acabar a primeira sessao que o
// usar. Comeca no primeiro uso a serio (o rato entra, o ecra abre, a projecao
// arranca) e acaba quando se para ou quando a ligacao fica fechada onceGrace.

import (
	"context"
	"encoding/json"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// onceMinutes e o Minutes de um acordo para uma so sessao.
const onceMinutes = -1

// onceGrace: uma falha curta da rede, ou sair do ecra e voltar, nao acaba a sessao.
const onceGrace = time.Minute

// use e o que o agente contou de um no desde que o acordo vale.
type use struct {
	used  bool
	alive time.Time // ultima vez que a sessao estava de pe
}

type agentNodeStatus struct {
	Connected   bool `json:"connected"`
	Controlling bool `json:"controlling"`
	Controlled  bool `json:"controlled"`
	Projecting  bool `json:"projecting"`
}

// watchUse guarda o que o estado do agente diz de cada no, para as duas sessoes.
func (s *Service) watchUse(status json.RawMessage, now time.Time) {
	var seen struct {
		Nodes  map[string]agentNodeStatus `json:"nodes"`
		Cables []media.Cable              `json:"cables"`
		// Bridges: um agente antigo nao os diz.
		Bridges []string `json:"bridges"`
	}
	if json.Unmarshal(status, &seen) != nil {
		return
	}
	media.Learn(seen.Cables)
	media.LearnBridges(seen.Bridges)
	for id, node := range seen.Nodes {
		s.noteUse(id, node.Controlling || node.Controlled, node.Connected, now)
		s.display.noteUse(id, node.Projecting, node.Projecting, now)
	}
}

func (s *Service) noteUse(id string, used, alive bool, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := s.uses[id]
	seen.used = seen.used || used
	if alive {
		seen.alive = now
	}
	s.uses[id] = seen
}

// forgetUse: o que se fez com o acordo anterior nao gasta o novo.
func (s *Service) forgetUse(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.uses, id)
}

// settleOnce marca o inicio da sessao unica e acaba o acordo quando ela acaba.
func (s *Service) settleOnce(ctx context.Context, e entry, now time.Time) {
	if e.grant.State != StateActive || e.grant.Minutes != onceMinutes {
		return
	}
	id := e.pairing.ID
	s.mu.Lock()
	seen := s.uses[id]
	if e.grant.StartedAt != nil && seen.alive.IsZero() {
		// O backend reiniciou a meio: da-lhe o mesmo tempo para voltar a aparecer.
		seen.alive = now
		s.uses[id] = seen
	}
	s.mu.Unlock()
	switch {
	case e.grant.StartedAt == nil && seen.used:
		_, _ = s.update(ctx, id, func(_ pairing.Pairing, g *Grant) error {
			if g.ID != e.grant.ID || g.State != StateActive {
				return errChanged
			}
			g.StartedAt = &now
			return nil
		})
	case e.grant.StartedAt != nil && now.Sub(seen.alive) > onceGrace:
		s.endOnce(ctx, e.pairing)
	}
}

func (s *Service) endOnce(ctx context.Context, p pairing.Pairing) (Node, error) {
	node, err := s.Leave(ctx, p.ID)
	if err == nil {
		s.peers.Notify(s.kind.title("Sessão única terminada: "), p.PeerName+": para voltar a usar é preciso um pedido novo.", false)
	}
	return node, err
}
