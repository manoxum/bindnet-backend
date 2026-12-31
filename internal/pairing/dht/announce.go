package dht

import (
	"context"
	"net/netip"
	"slices"
)

// announce diz aos nos mais chegados que se esta sob key; devolve quantos responderam.
func (c *Client) announce(ctx context.Context, known map[netip.AddrPort]*found, key Hash, port uint16) (accepted int) {
	list := []*found{}
	for _, f := range known {
		if f.token != "" && !f.boot {
			list = append(list, f)
		}
	}
	slices.SortFunc(list, nearest)
	done := make(chan error)
	list = list[:min(len(list), closest)]
	for _, f := range list {
		go func() {
			// implied_port 0: vale a porta que se diz, a do socket do punch.
			_, err := c.query(ctx, f.at, "announce_peer", map[string]any{"info_hash": key[:], "port": int(port), "token": f.token, "implied_port": 0})
			done <- err
		}()
	}
	for range list {
		if <-done == nil {
			accepted++
		}
	}
	return accepted
}
