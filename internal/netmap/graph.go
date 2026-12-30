// Package netmap junta o mapa completo da malha: este no, os emparelhados e,
// por eles, os mais remotos. So circulam nomes, ligacoes, canal e tempo, nunca
// enderecos; cada no decide o que conta (ver docs/SoT/architecture.md, «Mapa completo»).
package netmap

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

const (
	// maxHops e ate onde o mapa vai a partir de quem pergunta.
	maxHops  = 4
	maxNodes = 64
	maxLinks = 160
	maxName  = 80
)

const (
	Computer = "computer"
	Phone    = "phone"
	StateOn  = "on"
	StateOff = "off"
)

type Node struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	// You marca quem pediu o mapa.
	You bool `json:"you,omitempty"`
}

type Link struct {
	A       string `json:"a"`
	B       string `json:"b"`
	Channel string `json:"channel,omitempty"`
	Ms      *int   `json:"ms,omitempty"`
	// State vazio: nao se sabe se responde.
	State string `json:"state,omitempty"`
}

type Graph struct {
	// Self e o no que respondeu.
	Self  string `json:"self"`
	Nodes []Node `json:"nodes"`
	Links []Link `json:"links"`
}

var channels = []string{"network", "usb", "bluetooth", "p2p", "gateway"}

// shortID identifica um no sem contar a impressao digital dele.
func shortID(of string) string {
	sum := sha256.Sum256([]byte("bindnet-map:" + of))
	return hex.EncodeToString(sum[:8])
}

func (g *Graph) node(n Node) {
	n.Name = strings.TrimSpace(n.Name)
	if r := []rune(n.Name); len(r) > maxName {
		n.Name = string(r[:maxName])
	}
	if n.ID == "" || len(n.ID) > 32 || n.Kind != Computer && n.Kind != Phone {
		return
	}
	if at := slices.IndexFunc(g.Nodes, func(have Node) bool { return have.ID == n.ID }); at >= 0 {
		g.Nodes[at].You = g.Nodes[at].You || n.You
		return
	}
	if len(g.Nodes) < maxNodes {
		g.Nodes = append(g.Nodes, n)
	}
}

func (g *Graph) has(id string) bool {
	return slices.ContainsFunc(g.Nodes, func(n Node) bool { return n.ID == id })
}

// link junta uma ligacao; a mesma, vista dos dois lados, fica uma so com o que
// cada um sabe. Uma ligacao que responde nunca passa a parada.
func (g *Graph) link(l Link) {
	if !slices.Contains(channels, l.Channel) {
		l.Channel = ""
	}
	if l.Ms != nil && (*l.Ms < 0 || *l.Ms > 60000) {
		l.Ms = nil
	}
	if l.State != StateOn && l.State != StateOff {
		l.State = ""
	}
	if l.A == l.B || !g.has(l.A) || !g.has(l.B) {
		return
	}
	at := slices.IndexFunc(g.Links, func(have Link) bool {
		return have.A == l.A && have.B == l.B || have.A == l.B && have.B == l.A
	})
	if at < 0 {
		if len(g.Links) < maxLinks {
			g.Links = append(g.Links, l)
		}
		return
	}
	have := &g.Links[at]
	if have.Channel == "" {
		have.Channel, have.Ms = l.Channel, l.Ms
	} else if have.Ms == nil && have.Channel == l.Channel {
		have.Ms = l.Ms
	}
	if have.State == "" || l.State == StateOn {
		have.State = l.State
	}
}

// merge junta o que outro no contou, ja limpo pelos limites de node e link.
func (g *Graph) merge(other Graph) {
	for _, n := range other.Nodes {
		n.You = false
		g.node(n)
	}
	for _, l := range other.Links {
		g.link(l)
	}
}
