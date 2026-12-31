package dht

import (
	"bytes"
	"net/netip"
	"slices"
)

// learn junta n aos conhecidos. Cheio, sai o mais longe por perguntar: os primeiros nos
// falam de muitos que estao longe, e recusar os seguintes era perder os mais proximos.
func learn(known map[netip.AddrPort]*found, n node, key Hash) {
	if known[n.at] != nil {
		return
	}
	one := &found{node: n, distance: distance(n.id, key)}
	if len(known) >= maxKnown {
		var far *found
		for _, f := range known {
			if !f.asked && !f.boot && (far == nil || nearest(f, far) > 0) {
				far = f
			}
		}
		if far == nil || nearest(one, far) >= 0 {
			return
		}
		delete(known, far.at)
	}
	known[n.at] = one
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
