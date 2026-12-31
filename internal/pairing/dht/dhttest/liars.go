package dhttest

import (
	"bytes"
	"math/rand/v2"
	"net/netip"
	"slices"

	"bindnet/backend/internal/pairing/dht"
)

// LiePort e a porta de todos os enderecos inventados (ver Lie).
const LiePort = 38672

// Lie poe um no a inventar um IP novo a cada pergunta, como se viu na rede verdadeira.
func (n *Network) Lie() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.liar = netip.MustParseAddrPort("192.0.2.9:6881")
}

func invented() []byte {
	return pack(netip.AddrPortFrom(netip.AddrFrom4([4]byte{45, byte(rand.IntN(256)), byte(rand.IntN(256)), byte(rand.IntN(256))}), LiePort))
}

// Forget poe os count nos mais proximos de key a aceitar anuncios sem os guardar.
func (n *Network) Forget(key dht.Hash, count int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	all := []netip.AddrPort{}
	for at := range n.nodes {
		all = append(all, at)
	}
	far := func(at netip.AddrPort) []byte {
		d := n.nodes[at]
		for i := range d {
			d[i] ^= key[i]
		}
		return d[:]
	}
	slices.SortFunc(all, func(a, b netip.AddrPort) int { return bytes.Compare(far(a), far(b)) })
	for _, at := range all[:count] {
		n.forgets[at] = true
	}
}
