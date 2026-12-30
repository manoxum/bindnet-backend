package history

import (
	"encoding/json"
	"slices"
)

// Sentidos, vistos deste no: in = o outro controla ou ve este (ou este e monitor
// dele); out = este controla ou ve o outro (ou o outro e monitor deste).
const (
	In  = "in"
	Out = "out"
)

// Tipos de sessao.
const (
	Control = "control"
	Display = "display"
)

// So se guardam estas palavras: o que o agente disser fora delas ignora-se, por
// isso nenhum conteudo pode chegar ao registo.
var (
	knownKinds      = []string{Control, Display}
	knownDirections = []string{In, Out}
	knownUses       = []string{"control", "image", "sound", "files", "lent"}
	knownMedia      = []string{"network", "usb", "bluetooth", "gateway", "p2p"}
)

// Activity e uma sessao em uso agora, segundo o agente.
type Activity struct {
	Pairing   string   `json:"-"`
	Kind      string   `json:"kind"`
	Direction string   `json:"direction"`
	Uses      []string `json:"uses"`
	Medium    string   `json:"medium"`
}

type nodeStatus struct {
	// Sessions ausente: um agente anterior ao historico, que so diz quem controla.
	Sessions    *[]Activity `json:"sessions"`
	Controlling bool        `json:"controlling"`
	Controlled  bool        `json:"controlled"`
	Projecting  bool        `json:"projecting"`
	Links       []struct {
		Kind string `json:"kind"`
		Use  string `json:"use"`
	} `json:"links"`
}

// Read tira do estado do agente as sessoes em uso.
func Read(status json.RawMessage) ([]Activity, bool) {
	var seen struct {
		Nodes map[string]nodeStatus `json:"nodes"`
	}
	if json.Unmarshal(status, &seen) != nil {
		return nil, false
	}
	found := []Activity{}
	for id, node := range seen.Nodes {
		for _, activity := range node.activities() {
			activity.Pairing = id
			if activity.clean() {
				found = append(found, activity)
			}
		}
	}
	return found, true
}

func (n nodeStatus) activities() []Activity {
	if n.Sessions != nil {
		return *n.Sessions
	}
	medium, found := "", []Activity{}
	for _, link := range n.Links {
		if link.Use == "control" {
			medium = link.Kind
		}
	}
	// Nesse agente a janela de um monitor extra tambem conta como controlar.
	if n.Controlling && !n.Projecting {
		found = append(found, Activity{Kind: Control, Direction: Out, Uses: []string{"control"}, Medium: medium})
	}
	if n.Controlled {
		found = append(found, Activity{Kind: Control, Direction: In, Uses: []string{"control"}, Medium: medium})
	}
	return found
}

func (a *Activity) clean() bool {
	a.Uses = slices.DeleteFunc(slices.Clone(a.Uses), func(use string) bool { return !slices.Contains(knownUses, use) })
	if !slices.Contains(knownMedia, a.Medium) {
		a.Medium = ""
	}
	return slices.Contains(knownKinds, a.Kind) && slices.Contains(knownDirections, a.Direction)
}
