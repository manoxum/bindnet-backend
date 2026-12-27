package remotecontrol

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/phonedevices"
)

// AgentTunnel deixa um celular emparelhado chegar aos servicos deste computador
// por todos os canais do agente (USB, rede e Bluetooth). Nao depende de haver
// acordo de controle: vale o mesmo que o emparelhamento.
type AgentTunnel struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Issuer bool   `json:"issuer"`
	Name   string `json:"name"`
	// Node e o emparelhamento: o controle do mesmo no tem prioridade.
	Node string `json:"node"`
	// Media: por que meios se aceita quem usa os servicos.
	Media []string `json:"media"`
	// Cards: a camara e o micro dele que se podem usar aqui agora. Vao dentro da
	// entrada do celular para o programa de computador os passar sem os conhecer.
	Cards []phonedevices.Card `json:"cards,omitempty"`
}

// tunnelKeys deriva o identificador e a chave dos canais. Sao proprios: a
// sessao de controle do mesmo no pode estar aberta ao mesmo tempo.
func tunnelKeys(shared string) (id, key string) {
	secret, _ := hex.DecodeString(shared)
	derive := func(label string) []byte {
		h := hmac.New(sha256.New, secret)
		h.Write([]byte(label))
		return h.Sum(nil)
	}
	return hex.EncodeToString(derive("bindnet-tunnel-v1:id")[:16]), hex.EncodeToString(derive("bindnet-tunnel-v1:key"))
}

func agentTunnels(entries []entry, now time.Time) []AgentTunnel {
	tunnels := []AgentTunnel{}
	for _, e := range entries {
		p := e.pairing
		if !p.Mobile || p.SharedKey == "" || !p.Live(now) {
			continue
		}
		id, key := tunnelKeys(p.SharedKey)
		tunnels = append(tunnels, AgentTunnel{ID: id, Key: key, Issuer: p.Role == pairing.RoleIssuer, Name: p.PeerName, Node: p.ID, Media: e.grant.Media.Services})
	}
	return tunnels
}

func (s *Service) withCards(ctx context.Context, entries []entry, tunnels []AgentTunnel) ([]AgentTunnel, error) {
	live, display := []pairing.Pairing{}, map[string][]string{}
	for _, e := range entries {
		live, display[e.pairing.ID] = append(live, e.pairing), e.grant.Media.Display
	}
	cards, err := s.devices.Cards(ctx, live, display)
	for i := range tunnels {
		tunnels[i].Cards = cards[tunnels[i].Node]
	}
	return tunnels, err
}
