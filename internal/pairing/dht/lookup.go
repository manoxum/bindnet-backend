package dht

import (
	"context"
	"errors"
	"net/netip"
)

const (
	alpha      = 8
	maxQueries = 96
	// closest e spread: na rede real, dos 8 mais proximos que aceitam um anuncio muitos nao
	// o guardam (medido: 0 a 3 guardavam, e uma chave em cada quatro ficava sem nenhuma
	// copia). Anuncia-se a mais nos do que o BEP 5 pede, e le-se ate mais longe.
	closest  = 16
	spread   = 24
	maxPeers = 32
	maxKnown = 128
)

// ErrNoNetwork: nenhum no respondeu.
var ErrNoNetwork = errors.New("a rede pública (DHT) não respondeu: esta rede pode não deixar passar UDP")

type found struct {
	node
	boot, asked bool
	answered    bool
	token       string
	distance    Hash
}

// vote e quem disse um endereco: varias portas do mesmo computador valem um so.
type vote struct {
	by netip.Addr
	at netip.AddrPort
}

type answer struct {
	of  *found
	r   reply
	err error
}

// Result e o que se soube de uma volta pela DHT.
type Result struct {
	Peers    []netip.AddrPort
	Votes    map[netip.AddrPort]int // por quantos computadores diferentes cada um foi dito
	Answered int                    // nos que responderam
	Accepted int                    // nos que aceitaram o anuncio
	Seen     netip.Addr             // o IP por que a DHT nos ve, se o disser
}

// Lookup procura quem se anunciou sob key, partindo dos nos de bootstrap. Com port,
// anuncia tambem este computador (o IP e o que os nos veem) nos mais chegados a chave.
func (c *Client) Lookup(ctx context.Context, bootstrap []netip.AddrPort, key Hash, port uint16) (Result, error) {
	known := map[netip.AddrPort]*found{}
	for _, at := range bootstrap {
		known[at] = &found{node: node{at: at}, boot: true}
	}
	result, votes := Result{Peers: []netip.AddrPort{}, Votes: map[netip.AddrPort]int{}}, map[vote]bool{}
	answers, flying, sent := make(chan answer), 0, 0
	for {
		for ; flying < alpha && sent < maxQueries && ctx.Err() == nil; flying, sent = flying+1, sent+1 {
			next := pick(known)
			if next == nil {
				break
			}
			next.asked = true
			go func() {
				method, arguments := "get_peers", map[string]any{"info_hash": key[:]}
				if next.boot { // os de entrada respondem melhor a find_node
					method, arguments = "find_node", map[string]any{"target": key[:]}
				}
				r, err := c.query(ctx, next.at, method, arguments)
				answers <- answer{next, r, err}
			}()
		}
		if flying == 0 {
			break
		}
		a := <-answers
		flying--
		if a.err != nil {
			continue
		}
		result.Answered++
		if a.r.seen.IsValid() {
			result.Seen = a.r.seen
		}
		a.of.answered, a.of.token, a.of.distance = true, a.r.token, distance(a.r.id, key)
		for _, at := range a.r.peers {
			if result.Votes[at] == 0 && len(result.Peers) >= maxPeers || votes[vote{a.of.at.Addr(), at}] {
				continue
			}
			votes[vote{a.of.at.Addr(), at}] = true
			if result.Votes[at]++; result.Votes[at] == 1 {
				result.Peers = append(result.Peers, at)
			}
		}
		for _, n := range a.r.nodes {
			learn(known, n, key)
		}
	}
	if result.Answered == 0 {
		return result, errors.Join(ErrNoNetwork, ctx.Err())
	}
	if port != 0 {
		result.Accepted = c.announce(ctx, known, key, port)
	}
	return result, ctx.Err()
}
