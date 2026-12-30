package remotecontrol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"slices"
	"strings"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/resume"
)

// AgentNode acrescenta o que o programa de computador precisa para se ligar.
type AgentNode struct {
	Node
	Key    string   `json:"key"`
	Issuer bool     `json:"issuer"`
	Hosts  []string `json:"hosts"`
	// View cresce a cada «Ver ecrã» no painel: o agente abre entao a janela.
	View int `json:"view"`
	// Display e o sentido do ecra externo ("" = sem sessao); Project cresce a
	// cada «Projetar»: o agente abre entao o monitor extra.
	Display string `json:"display"`
	Project int    `json:"project"`
	// ScreenProject cresce a cada «Projetar neste monitor»; ScreenProjectMonitor
	// e o monitor escolhido, vazio para devolvê-lo a este computador.
	ScreenProject        int    `json:"screenProject"`
	ScreenProjectMonitor string `json:"screenProjectMonitor"`
	// RestoreApproved: carimbo novo quando o outro computador conferiu o PIN (pacote restore).
	RestoreApproved int64 `json:"restoreApproved,omitempty"`
	// Restore: «Repor a sessão» ligado no acordo deste no.
	Restore bool `json:"restore,omitempty"`
	// DebugAsk: pedido fresco para ligar ou desligar a depuracao do celular.
	DebugAsk *DebugAsk `json:"debugAsk,omitempty"`
	// Session: quando o no retoma sem perguntar; nulo com a regra desligada.
	Session *resume.Wire `json:"session,omitempty"`
	// MonitorSide e o lado deste ecra onde o monitor extra deve ficar.
	MonitorSide string `json:"monitorSide"`
	// MonitorX e MonitorY sao a celula da grelha onde ele foi posto (0,0 = sem celula).
	MonitorX int `json:"monitorX"`
	MonitorY int `json:"monitorY"`
	// MonitorW e o numero de celulas que ocupa em largura e em altura.
	MonitorW int `json:"monitorW"`
	MonitorH int `json:"monitorH"`
	// ControlMedia e DisplayMedia: por que meios cada sessao e aceite aqui.
	ControlMedia []string `json:"controlMedia"`
	DisplayMedia []string `json:"displayMedia"`
}

func newAgentNode(p pairing.Pairing, n Node, view int) AgentNode {
	return AgentNode{Node: n, Key: controlKey(p.SharedKey, n.Grant.ID), Issuer: p.Role == pairing.RoleIssuer, Hosts: hosts(p), View: view}
}

// controlKey deriva a chave de um acordo: quem a tiver nao assina pedidos do
// emparelhamento, e deixa de servir quando o acordo acaba.
func controlKey(shared, grant string) string {
	key, _ := hex.DecodeString(shared)
	h := hmac.New(sha256.New, key)
	h.Write([]byte("bindnet-control-v1:" + grant))
	return hex.EncodeToString(h.Sum(nil))
}

// hosts sao os enderecos de rede do outro no; o gateway fica de fora, porque
// o controle vai sempre direto.
func hosts(p pairing.Pairing) []string {
	found := []string{}
	for _, channel := range slices.Concat(p.Channels, p.ManualChannels) {
		host, _, err := net.SplitHostPort(channel)
		if err == nil && !strings.Contains(channel, "://") && !slices.Contains(found, host) {
			found = append(found, host)
		}
	}
	return found
}

// tagOf resume o que o agente tem, para so lhe responder quando muda.
func tagOf(parts ...any) string {
	raw, _ := json.Marshal(parts)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}
