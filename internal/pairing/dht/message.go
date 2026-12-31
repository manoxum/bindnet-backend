package dht

import (
	"encoding/binary"
	"net/netip"
)

const (
	// Uma resposta so traz isto, por muito que diga: o resto ignora-se.
	maxNodes  = 16
	maxValues = 50
	nodeSize  = 26 // ID (20), IPv4 (4) e porta (2)
	maxToken  = 64
)

// Hash e uma chave ou o ID de um no.
type Hash [20]byte

type node struct {
	id Hash
	at netip.AddrPort
}

type reply struct {
	id    Hash
	nodes []node
	peers []netip.AddrPort
	token string
	seen  netip.Addr // o IP por que o no nos ve (BEP 42), se o disser
}

// Usable diz se a um endereco vindo de estranhos se pode mandar alguma coisa: nunca para a
// rede de casa, para o proprio computador, para grupos ou para as portas de servico.
func Usable(at netip.AddrPort) bool {
	ip := at.Addr()
	return ip.Is4() && ip.IsGlobalUnicast() && !ip.IsPrivate() && !cgnat.Contains(ip) && ip.As4()[0] != 0 && ip.As4()[0] < 224 && at.Port() >= 1024
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func compact(data string) netip.AddrPort {
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte([]byte(data[:4]))), binary.BigEndian.Uint16([]byte(data[4:6])))
}

// readReply le uma resposta ("y":"r") e o numero da transacao a que responde.
func readReply(packet []byte) (transaction string, r reply, ok bool) {
	value, err := Decode(packet)
	message, _ := value.(map[string]any)
	body, _ := message["r"].(map[string]any)
	transaction, _ = message["t"].(string)
	id, _ := body["id"].(string)
	if err != nil || message["y"] != "r" || len(id) != len(r.id) {
		return "", r, false
	}
	copy(r.id[:], id)
	nodes, _ := body["nodes"].(string)
	for ; len(nodes) >= nodeSize && len(r.nodes) < maxNodes; nodes = nodes[nodeSize:] {
		n := node{at: compact(nodes[20:nodeSize])}
		copy(n.id[:], nodes[:20])
		if Usable(n.at) {
			r.nodes = append(r.nodes, n)
		}
	}
	values, _ := body["values"].([]any)
	for _, one := range values {
		if text, ok := one.(string); ok && len(text) == 6 && len(r.peers) < maxValues && Usable(compact(text)) {
			r.peers = append(r.peers, compact(text))
		}
	}
	if token, _ := body["token"].(string); len(token) <= maxToken {
		r.token = token
	}
	if ip, _ := message["ip"].(string); len(ip) == 6 {
		r.seen = compact(ip).Addr()
	}
	return transaction, r, true
}
