package dht

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"slices"
)

const (
	alpha      = 4
	maxQueries = 48
	closest    = 8
	maxPeers   = 32
	maxKnown   = 128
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

type answer struct {
	of  *found
	r   reply
	err error
}

// Lookup procura quem se anunciou sob key, partindo dos nos de bootstrap. Com port,
// anuncia tambem este computador (o IP e o que os nos veem) nos mais chegados a chave.
func (c *Client) Lookup(ctx context.Context, bootstrap []netip.AddrPort, key Hash, port uint16) ([]netip.AddrPort, error) {
	known := map[netip.AddrPort]*found{}
	for _, at := range bootstrap {
		known[at] = &found{node: node{at: at}, boot: true}
	}
	peers, seen := []netip.AddrPort{}, map[netip.AddrPort]bool{}
	answers, flying, sent, answered := make(chan answer), 0, 0, 0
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
		answered++
		a.of.answered, a.of.token, a.of.distance = true, a.r.token, distance(a.r.id, key)
		for _, at := range a.r.peers {
			if !seen[at] && len(peers) < maxPeers {
				seen[at], peers = true, append(peers, at)
			}
		}
		for _, n := range a.r.nodes {
			if known[n.at] == nil && len(known) < maxKnown {
				known[n.at] = &found{node: n, distance: distance(n.id, key)}
			}
		}
	}
	if answered == 0 {
		return nil, errors.Join(ErrNoNetwork, ctx.Err())
	}
	if port != 0 {
		c.announce(ctx, known, key, port)
	}
	return peers, ctx.Err()
}

func distance(a, b Hash) (d Hash) {
	for i := range d {
		d[i] = a[i] ^ b[i]
	}
	return d
}

func nearest(a, b *found) int { return bytes.Compare(a.distance[:], b.distance[:]) }

// pick da o proximo a perguntar: os de entrada primeiro, depois os mais chegados; nil
// quando os mais chegados ja foram todos perguntados.
func pick(known map[netip.AddrPort]*found) *found {
	list := []*found{}
	for _, f := range known {
		if f.boot && !f.asked {
			return f
		}
		if !f.boot {
			list = append(list, f)
		}
	}
	slices.SortFunc(list, nearest)
	live := 0
	for _, f := range list {
		if !f.asked {
			return f
		}
		if f.answered {
			live++
		}
		if live == closest {
			break
		}
	}
	return nil
}

func (c *Client) announce(ctx context.Context, known map[netip.AddrPort]*found, key Hash, port uint16) {
	list := []*found{}
	for _, f := range known {
		if f.token != "" && !f.boot {
			list = append(list, f)
		}
	}
	slices.SortFunc(list, nearest)
	done := make(chan struct{})
	list = list[:min(len(list), closest)]
	for _, f := range list {
		go func() {
			// implied_port 0: vale a porta que se diz, a do socket do punch.
			_, _ = c.query(ctx, f.at, "announce_peer", map[string]any{"info_hash": key[:], "port": int(port), "token": f.token, "implied_port": 0})
			done <- struct{}{}
		}()
	}
	for range list {
		<-done
	}
}
