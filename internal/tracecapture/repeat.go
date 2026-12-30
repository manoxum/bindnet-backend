package tracecapture

import (
	"maps"
	"sync"
	"time"

	"bindnet/backend/internal/trace"
)

const (
	repeatWindow = time.Minute
	repeatKeys   = 4096
)

// repeats junta o que se repete (sondagens, pedacos do mesmo ficheiro,
// tentativas): a primeira vez regista-se logo; as outras, numa so linha com a
// contagem quando a janela acaba.
type repeats struct {
	mu   sync.Mutex
	seen map[string]*repeated
}

type repeated struct {
	since time.Time
	count int
	last  trace.Event
}

// line e a linha que conta as repeticoes; ok = ha alguma por dizer.
func (r *repeated) line() (trace.Event, bool) {
	e := r.last
	e.ID, e.Details = "", maps.Clone(e.Details)
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details["repeated"] = r.count
	return e, r.count > 0
}

// pass diz se e acontecimento se regista ja.
func (r *repeats) pass(key string, e trace.Event, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = map[string]*repeated{}
	}
	if found := r.seen[key]; found != nil {
		found.count, found.last = found.count+1, e
		found.last.At = now
		return false
	}
	// Quem varre enderecos nao faz a memoria crescer: o que e novo passa sem se guardar.
	if len(r.seen) < repeatKeys {
		r.seen[key] = &repeated{since: now}
	}
	return true
}

// expired fecha as janelas acabadas e devolve as contagens por registar.
func (r *repeats) expired(now time.Time) []trace.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var lines []trace.Event
	for key, found := range r.seen {
		if now.Sub(found.since) < repeatWindow {
			continue
		}
		if e, ok := found.line(); ok {
			lines = append(lines, e)
		}
		delete(r.seen, key)
	}
	return lines
}
