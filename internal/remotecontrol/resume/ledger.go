package resume

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"
)

// ledger sao as autorizacoes, so em memoria: o backend que arranca nao traz nenhuma.
type ledger struct {
	epoch string // muda a cada arranque

	mu    sync.Mutex
	since map[string]int64 // no -> quando foi autorizado, em milissegundos
	gated map[string]bool  // o agente diz que tem o no trancado
}

func newLedger() *ledger {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	return &ledger{epoch: hex.EncodeToString(raw), since: map[string]int64{}, gated: map[string]bool{}}
}

// authorize carimba o no; o carimbo so cresce, para o agente dar por ele.
func (l *ledger) authorize(id string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.since[id] = max(now.UnixMilli(), l.since[id]+1)
	delete(l.gated, id)
}

func (l *ledger) lock(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.since, id)
}

func (l *ledger) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.since)
}

// observe segue o que o agente diz: ele mede as falhas de ligacao e os seus arranques.
func (l *ledger) observe(status json.RawMessage) {
	var seen struct {
		Nodes map[string]struct {
			Gated bool `json:"gated"`
		} `json:"nodes"`
	}
	if json.Unmarshal(status, &seen) != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, node := range seen.Nodes {
		if node.Gated {
			l.gated[id] = true
		} else {
			delete(l.gated, id)
		}
	}
}

// at devolve o carimbo (0 = trancado) e se o agente o tem trancado.
func (l *ledger) at(id string) (int64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.since[id], l.gated[id]
}
