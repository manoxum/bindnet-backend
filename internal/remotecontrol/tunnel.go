package remotecontrol

import (
	"context"
	"encoding/hex"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/remotecontrol/phonedevices"
)

// AgentTunnel deixa um celular emparelhado chegar aos servicos deste computador
// por todos os canais do agente (USB, rede e Bluetooth), e dois computadores
// trocarem servicos pela internet direta. Nao depende de haver acordo de
// controle: vale o mesmo que o emparelhamento.
type AgentTunnel struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Issuer bool   `json:"issuer"`
	Name   string `json:"name"`
	// Node e o emparelhamento: o controle do mesmo no tem prioridade.
	Node string `json:"node"`
	// Media: por que meios se aceita quem usa os servicos.
	Media []string `json:"media"`
	// Entrance, so entre computadores: a chave com que o backend prova ao agente
	// que e ele a pedir ligacoes (ver agentlink).
	Entrance string `json:"entrance,omitempty"`
	// Asks, so num celular: a mesma chave, so para perguntar por que meio chegam
	// os pedidos dele. Outro campo porque um agente antigo tomaria Entrance por um
	// computador.
	Asks string `json:"asks,omitempty"`
	// Cards: a camara e o micro dele que se podem usar aqui agora. Vao dentro da
	// entrada do celular para o programa de computador os passar sem os conhecer.
	Cards []phonedevices.Card `json:"cards,omitempty"`
}

// agentTunnels: celulares por todos os canais; computadores so pela internet
// direta e so quando os dois a aceitam (direct), porque na rede local e pelo
// gateway os nginx falam um com o outro sem o agente.
func agentTunnels(entries []entry, direct map[string]bool, now time.Time) []AgentTunnel {
	tunnels := []AgentTunnel{}
	for _, e := range entries {
		p := e.pairing
		if !p.Mobile && !direct[p.ID] || p.SharedKey == "" || !p.Live(now) {
			continue
		}
		keys := agentlink.KeysOf(p.SharedKey)
		tunnel := AgentTunnel{ID: hex.EncodeToString(keys.ID[:]), Key: hex.EncodeToString(keys.Key), Issuer: p.Role == pairing.RoleIssuer, Name: p.PeerName, Node: p.ID, Media: e.grant.Media.Services}
		if p.Mobile {
			tunnel.Asks = hex.EncodeToString(keys.Entrance)
		} else {
			tunnel.Media, tunnel.Entrance = []string{media.P2P}, hex.EncodeToString(keys.Entrance)
		}
		tunnels = append(tunnels, tunnel)
	}
	return tunnels
}

func (s *Service) withCards(ctx context.Context, entries []entry, tunnels []AgentTunnel) ([]AgentTunnel, error) {
	live, display := []pairing.Pairing{}, map[string][]string{}
	for _, e := range entries {
		live, display[e.pairing.ID] = append(live, e.pairing), e.grant.reach().Display
	}
	cards, err := s.devices.Cards(ctx, live, display)
	for i := range tunnels {
		tunnels[i].Cards = cards[tunnels[i].Node]
	}
	return tunnels, err
}
