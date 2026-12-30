package netmap

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing"
)

// hopTime e o que se espera por cada salto que falta.
const hopTime = 2500 * time.Millisecond

// source e o que o mapa precisa de saber deste no.
type source interface {
	Self(ctx context.Context) (fingerprint, name string, err error)
	Live(ctx context.Context) ([]pairing.Pairing, error)
	// Shares: a malha deste no envia; sem isso nao conta os seus aos outros.
	Shares(ctx context.Context) bool
	// Visible: o celular mostra-se na malha.
	Visible(ctx context.Context, pr pairing.Pairing) bool
	Status() json.RawMessage
	PeerRequest(ctx context.Context, pr pairing.Pairing, method, suffix string, query url.Values, sigBody []byte, open func() (io.Reader, int64, error)) (*http.Response, error)
}

// request diz quem pergunta: o painel (asker vazio) ou um emparelhado.
type request struct {
	asker pairing.Pairing
	hops  int
	// seen sao os nos que ja alguem vai perguntar: nao se perguntam outra vez.
	seen []string
}

func build(ctx context.Context, from source, ask request) (Graph, error) {
	fingerprint, name, err := from.Self(ctx)
	if err != nil {
		return Graph{}, err
	}
	me := shortID(fingerprint)
	g := Graph{Self: me, Links: []Link{}}
	g.node(Node{ID: me, Name: name, Kind: Computer})
	peer := ask.asker.ID != "" && !ask.asker.Mobile
	if peer && !from.Shares(ctx) {
		return g, nil
	}
	live, err := from.Live(ctx)
	if err != nil {
		return g, err
	}
	channels := open(from.Status())
	seen := append(slices.Clone(ask.seen), me)
	var ahead []pairing.Pairing
	ids := map[string]string{}
	for _, pr := range live {
		kind, id, asking := Computer, shortID(pr.PeerFingerprint), pr.ID == ask.asker.ID
		if pr.PeerFingerprint == "" {
			id = shortID(pr.ID)
		}
		if pr.Mobile {
			kind, id = Phone, shortID(fingerprint+"/"+pr.ID)
			if ask.asker.ID != "" && !asking && !from.Visible(ctx, pr) {
				continue
			}
		} else if asking {
			// Quem pergunta conhece a sua propria ligacao a este no.
			continue
		}
		g.node(Node{ID: id, Name: pr.PeerName, Kind: kind, You: asking})
		link := Link{A: me, B: id}
		if now, ok := channels[pr.ID]; ok {
			link.Channel, link.Ms, link.State = now.name, now.ms, StateOn
		} else if asking {
			link.State = StateOn
		}
		g.link(link)
		if !pr.Mobile {
			ids[pr.ID] = id
			if ask.hops > 0 && !slices.Contains(ask.seen, id) {
				ahead = append(ahead, pr)
			}
			seen = append(seen, id)
		}
	}
	expand(ctx, from, &g, ahead, ids, ask.hops, seen)
	return g, nil
}

// expand pergunta aos vizinhos, em paralelo, o que ha para la deles.
func expand(ctx context.Context, from source, g *Graph, ahead []pairing.Pairing, ids map[string]string, hops int, seen []string) {
	if len(seen) > maxNodes {
		seen = seen[len(seen)-maxNodes:]
	}
	answers := make([]*Graph, len(ahead))
	reached := make([]bool, len(ahead))
	var wait sync.WaitGroup
	for i, pr := range ahead {
		wait.Add(1)
		go func() {
			defer wait.Done()
			ctx, cancel := context.WithTimeout(ctx, time.Duration(hops)*hopTime)
			defer cancel()
			query := url.Values{"hops": {strconv.Itoa(hops - 1)}, "seen": {strings.Join(seen, ",")}}
			resp, err := from.PeerRequest(ctx, pr, http.MethodGet, "/"+pr.ID+"/map", query, nil, nil)
			if err != nil {
				log.Printf("[backend] mapa: %s não respondeu: %v", pr.PeerName, err)
				return
			}
			defer resp.Body.Close()
			// Uma versao sem mapa responde 404: esta la, mas nao conta mais nada.
			reached[i] = true
			var other Graph
			if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<18)).Decode(&other) == nil {
				answers[i] = &other
			}
		}()
	}
	wait.Wait()
	for i, pr := range ahead {
		state := StateOff
		if reached[i] {
			state = StateOn
		}
		g.link(Link{A: g.Self, B: ids[pr.ID], State: state})
		if answers[i] != nil {
			g.merge(*answers[i])
		}
	}
}
