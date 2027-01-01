package linkrules

import (
	"sync"
	"time"
)

const (
	triesEach = 5 // por endereco e link
	// Pelo gateway todos chegam com o mesmo endereco: um limite baixo deixava um
	// desconhecido fechar a porta a quem sabe a senha. Com 6 caracteres, 60 por minuto nao chegam longe.
	triesAll   = 60
	triesSpan  = time.Minute
	triesNames = 5000
)

// checking: conferir uma senha custa processador de proposito; duas de cada vez, para nao o encher.
var checking = make(chan struct{}, 2)

// tries conta as senhas experimentadas no ultimo minuto.
type tries struct {
	mu    sync.Mutex
	seen  map[string]int
	since time.Time
}

// allowed conta a tentativa antes de a conferir: pedidos ao mesmo tempo nao passam o limite.
func (t *tries) allowed(token, from string, shared bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seen == nil || time.Since(t.since) > triesSpan {
		t.seen, t.since = map[string]int{}, time.Now()
	}
	one := token + " " + from
	if !shared && t.seen[one] >= triesEach || t.seen[token] >= triesAll || len(t.seen) >= triesNames {
		return false
	}
	t.seen[one]++
	t.seen[token]++
	return true
}

// forgive esquece as tentativas de quem acertou.
func (t *tries) forgive(token, from string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	one := token + " " + from
	t.seen[token] = max(0, t.seen[token]-t.seen[one])
	delete(t.seen, one)
}
