package via

import (
	"log"
	"sync"
	"time"
)

const (
	// maxCarried ligacoes de outros a passar por este no ao mesmo tempo.
	maxCarried = 4
	perPeer    = 2  // dessas, pedidas pelo mesmo no
	perMinute  = 12 // perguntas de cada no
	remember   = 2 * time.Minute
)

// limits e o que este no gasta com os outros.
type limits struct {
	mu    sync.Mutex
	seen  map[string]time.Time
	paces map[string]*pace
	busy  int
	by    map[string]int
}

type pace struct {
	from time.Time
	used int
}

// fresh: esta pergunta ainda nao passou por aqui (numa malha com voltas ela regressa).
func (l *limits) fresh(nonce string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[string]time.Time{}
	}
	now := time.Now()
	for one, at := range l.seen {
		if now.Sub(at) > remember {
			delete(l.seen, one)
		}
	}
	_, known := l.seen[nonce]
	l.seen[nonce] = now
	return !known
}

func (l *limits) allow(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.paces == nil {
		l.paces = map[string]*pace{}
	}
	now, p := time.Now(), l.paces[id]
	if p == nil || now.Sub(p.from) >= time.Minute {
		p = &pace{from: now}
		l.paces[id] = p
	}
	p.used++
	return p.used <= perMinute
}

// take reserva lugar para levar uma ligacao; give devolve-o.
func (l *limits) take(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.busy >= maxCarried || l.by[id] >= perPeer {
		return false
	}
	if l.by == nil {
		l.by = map[string]int{}
	}
	l.busy++
	l.by[id]++
	return true
}

func (l *limits) give(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.busy--
	if l.by[id]--; l.by[id] == 0 {
		delete(l.by, id)
	}
}

// trace escreve no diario sem IDs, nomes nem enderecos.
func trace(format string, values ...any) { log.Printf("[backend] pela malha: "+format, values...) }
