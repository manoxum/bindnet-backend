package relay

import (
	"context"
	"encoding/json"
	"log"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
)

// message junta o que se diz a p: o que se lhe repassa e a quem se repassam os
// servicos dele. O dono ve o nome de quem usa: e a unica forma de o saber.
func message(p model.Pairing, links []Link) *protocol.RelayMessage {
	m := &protocol.RelayMessage{}
	for _, link := range links {
		if link.Reason != "" {
			continue
		}
		if link.To.ID == p.ID && len(m.Services) < maxEntries {
			m.Services = append(m.Services, protocol.RelayService{Service: link.Service, Owner: link.Owner.PeerName, OwnerFingerprint: link.OwnerFingerprint})
		}
		if link.Owner.ID == p.ID && len(m.Targets) < maxEntries {
			m.Targets = append(m.Targets, protocol.RelayTarget{Service: link.Service, Node: link.To.PeerName, Fingerprint: link.To.PeerFingerprint})
		}
	}
	return m
}

// MessageFor e a parte da repartilha na resposta ao status de p. Um celular nao
// a recebe. Mesmo vazia diz ao par que este no conhece a repartilha.
func (s *Relay) MessageFor(ctx context.Context, p model.Pairing) (*protocol.RelayMessage, error) {
	if p.Mobile {
		return nil, nil
	}
	links, err := s.Links(ctx)
	if err != nil {
		return nil, err
	}
	return message(p, links), nil
}

// Announce avisa os pares para quem algo mudou na repartilha: sem isto, um
// servico retirado pelo dono so desapareceria no ciclo seguinte de cada um.
func (s *Relay) Announce(ctx context.Context) {
	if err := sweep(ctx, s.DB); err != nil {
		log.Printf("[backend] repartilha: %v", err)
		return
	}
	links, err := s.Links(ctx)
	if err != nil {
		log.Printf("[backend] repartilha: %v", err)
		return
	}
	live, err := s.Live(ctx)
	if err != nil {
		return
	}
	var changed []model.Pairing
	s.mu.Lock()
	first, now := s.announced == nil, map[string]string{}
	for _, p := range live {
		if p.Mobile {
			continue
		}
		raw, _ := json.Marshal(message(p, links))
		now[p.ID] = string(raw)
		if before, known := s.announced[p.ID]; !first && now[p.ID] != before && (known || now[p.ID] != "{}") {
			changed = append(changed, p)
		}
	}
	s.announced = now
	s.mu.Unlock()
	for _, p := range changed {
		s.PushChanged(p)
	}
}
