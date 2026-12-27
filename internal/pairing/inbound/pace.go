package inbound

import (
	"sync"
	"time"
)

const (
	// requestsPerSource: um no pede, engana-se e volta a pedir; nao pede vinte vezes.
	requestsPerSource = 4
	// requestsOverall cobre quem muda de endereco e os pedidos pelo gateway, que
	// chegam todos sem endereco.
	requestsOverall = 12
	requestWindow   = 10 * time.Minute
)

// requestPace trava quem, sem estar emparelhado, enche a lista de pedidos por
// decidir (maxPendingIn) e as notificacoes do dono.
type requestPace struct {
	mu       sync.Mutex
	bySource map[string][]time.Time
	overall  []time.Time
}

func recent(times []time.Time, now time.Time) []time.Time {
	kept := times[:0]
	for _, at := range times {
		if now.Sub(at) < requestWindow {
			kept = append(kept, at)
		}
	}
	return kept
}

// allow conta o pedido e diz se ainda cabe.
func (p *requestPace) allow(source string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, times := range p.bySource {
		if times = recent(times, now); len(times) == 0 {
			delete(p.bySource, key)
		} else {
			p.bySource[key] = times
		}
	}
	p.overall = recent(p.overall, now)
	if len(p.overall) >= requestsOverall || len(p.bySource[source]) >= requestsPerSource {
		return false
	}
	if p.bySource == nil {
		p.bySource = map[string][]time.Time{}
	}
	p.bySource[source] = append(p.bySource[source], now)
	p.overall = append(p.overall, now)
	return true
}
