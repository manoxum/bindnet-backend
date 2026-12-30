package netmap

import "encoding/json"

type channel struct {
	name string
	ms   *int
}

type agentLinks struct {
	Kind      string `json:"kind"`
	LatencyMs *int   `json:"latencyMs"`
}

// open diz, pelo estado do programa deste computador, qual e o canal aberto
// mais rapido com cada emparelhado. So le o que ja ha: nada se sonda.
func open(status json.RawMessage) map[string]channel {
	var seen struct {
		Nodes map[string]struct {
			Links []agentLinks `json:"links"`
		} `json:"nodes"`
		Services map[string][]agentLinks `json:"services"`
	}
	found := map[string]channel{}
	if json.Unmarshal(status, &seen) != nil {
		return found
	}
	add := func(id string, links []agentLinks) {
		for _, link := range links {
			now := channel{link.Kind, link.LatencyMs}
			if now.name == "" {
				now.name = "network"
			}
			best, had := found[id]
			if !had || now.ms != nil && (best.ms == nil || *now.ms < *best.ms) {
				found[id] = now
			}
		}
	}
	for id, node := range seen.Nodes {
		add(id, node.Links)
	}
	for id, links := range seen.Services {
		add(id, links)
	}
	return found
}
