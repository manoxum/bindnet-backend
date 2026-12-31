// Package dhttest e uma DHT inteira em memoria, com varios nos: os ensaios nunca mandam um
// pacote para fora do processo.
package dhttest

import (
	"crypto/sha1"
	"encoding/binary"
	"net/netip"
	"sync"

	"bindnet/backend/internal/pairing/dht"
)

const size = 24

// Network entrega pacotes entre os nos e os clientes.
type Network struct {
	mu      sync.Mutex
	nodes   map[netip.AddrPort]dht.Hash
	stored  map[netip.AddrPort]map[dht.Hash][]netip.AddrPort
	clients map[netip.AddrPort]*conn
	liar    netip.AddrPort // ver liars.go
	forgets map[netip.AddrPort]bool
}

// New faz uma DHT com os seus nos.
func New() *Network {
	n := &Network{nodes: map[netip.AddrPort]dht.Hash{}, stored: map[netip.AddrPort]map[dht.Hash][]netip.AddrPort{}, clients: map[netip.AddrPort]*conn{}, forgets: map[netip.AddrPort]bool{}}
	for i := range size {
		at := netip.AddrPortFrom(netip.AddrFrom4([4]byte{192, 0, 2, byte(i + 1)}), 6881)
		n.nodes[at], n.stored[at] = sha1.Sum([]byte{byte(i)}), map[dht.Hash][]netip.AddrPort{}
	}
	return n
}

// Bootstrap e o endereco de entrada.
func (n *Network) Bootstrap() []netip.AddrPort {
	return []netip.AddrPort{netip.MustParseAddrPort("192.0.2.1:6881")}
}

// Publish poe peer sob key em todos os nos, como faria um estranho.
func (n *Network) Publish(key dht.Hash, peer netip.AddrPort) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, s := range n.stored {
		s[key] = append(s[key], peer)
	}
}

// Stored diz o que ha sob key, sem repeticoes.
func (n *Network) Stored(key dht.Hash) []netip.AddrPort {
	n.mu.Lock()
	defer n.mu.Unlock()
	seen, all := map[netip.AddrPort]bool{}, []netip.AddrPort{}
	for _, s := range n.stored {
		for _, p := range s[key] {
			if !seen[p] {
				seen[p], all = true, append(all, p)
			}
		}
	}
	return all
}

func pack(at netip.AddrPort) []byte {
	ip := at.Addr().As4()
	return binary.BigEndian.AppendUint16(ip[:], at.Port())
}

// answer faz o que o no em to responde a pergunta de from.
func (n *Network) answer(from, to netip.AddrPort, packet []byte) []byte {
	value, err := dht.Decode(packet)
	message, _ := value.(map[string]any)
	a, _ := message["a"].(map[string]any)
	id, known := n.nodes[to]
	if err != nil || !known {
		return nil
	}
	body := map[string]any{"id": id[:]}
	var key dht.Hash
	hash, _ := a["info_hash"].(string)
	copy(key[:], hash)
	switch message["q"] {
	case "announce_peer":
		port, _ := a["port"].(int)
		if a["token"] != "t"+from.Addr().String() {
			return nil
		}
		peer := netip.AddrPortFrom(from.Addr(), uint16(port))
		for _, p := range n.stored[to][key] {
			if p == peer {
				peer = netip.AddrPort{}
			}
		}
		if peer.IsValid() && !n.forgets[to] {
			n.stored[to][key] = append(n.stored[to][key], peer)
		}
	default:
		nodes := []byte{}
		for at, other := range n.nodes { // a ordem ao acaso do mapa da uns diferentes de cada vez
			if len(nodes) < 8*26 && at != to {
				nodes = append(append(nodes, other[:]...), pack(at)...)
			}
		}
		body["nodes"] = nodes
		if message["q"] == "get_peers" {
			values := []any{}
			for _, p := range n.stored[to][key] {
				values = append(values, pack(p))
			}
			if to == n.liar {
				values = append(values, invented())
			}
			body["token"], body["values"] = "t"+from.Addr().String(), values
		}
	}
	return dht.Encode(map[string]any{"t": message["t"], "y": "r", "r": body})
}
