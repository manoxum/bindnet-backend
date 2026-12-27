package remotecontrol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"bindnet/backend/internal/pairing"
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
