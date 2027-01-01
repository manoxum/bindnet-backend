package path

import (
	"context"
	"slices"
	"sync"
	"time"
)

// Log acompanha um pedido. Um *Log nil nao regista nada: serve a quem procura sem ninguem a espera.
type Log struct {
	mu    sync.Mutex
	from  time.Time
	used  string
	total time.Duration
	tries []*attempt
}

type attempt struct {
	kind, result string
	from         time.Time
	took         time.Duration
}

// New comeca a contar agora.
func New() *Log { return &Log{from: time.Now()} }

type key struct{}

// With leva l a quem trabalha com ctx, e From devolve-o (nil se nao houver).
func With(ctx context.Context, l *Log) context.Context { return context.WithValue(ctx, key{}, l) }

func From(ctx context.Context) *Log {
	l, _ := ctx.Value(key{}).(*Log)
	return l
}

// Started devolve o registo de ctx ou, sem procura antes, um que comeca agora.
func Started(ctx context.Context) *Log {
	if l := From(ctx); l != nil {
		return l
	}
	return New()
}

// of da a tentativa de kind; com l.mu.
func (l *Log) of(kind string) *attempt {
	at := slices.IndexFunc(l.tries, func(a *attempt) bool { return a.kind == kind })
	if at < 0 {
		l.tries = append(l.tries, &attempt{kind: kind, from: time.Now()})
		at = len(l.tries) - 1
	}
	return l.tries[at]
}

// Begin: comecou-se a tentar kind. Repetir nao recomeca a contar.
func (l *Log) Begin(kind string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.of(kind)
}

// End diz como correu kind. Ter localizado o outro ou ter servido nao se desdiz, nem se muda
// nada depois de o pedido ter seguido.
func (l *Log) End(kind, result string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if a := l.of(kind); l.used == "" && a.result != Found && a.result != result {
		a.result, a.took = result, time.Since(a.from)
	}
}

// Use: o pedido segue por kind. So o primeiro conta.
func (l *Log) Use(kind string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used != "" {
		return
	}
	a := l.of(kind)
	l.used, l.total = kind, time.Since(l.from)
	a.result, a.took = Used, time.Since(a.from)
}

// Chosen e o caminho usado; "" enquanto nao ha.
func (l *Log) Chosen() string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.used
}

// Way e o resumo neste momento.
func (l *Log) Way() *Way {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.way(l.used, l.total)
}

// As e o resumo que segue no pedido, ja a contar que ele va por kind.
func (l *Log) As(kind string) *Way {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used != "" {
		return l.way(l.used, l.total)
	}
	return l.way(kind, time.Since(l.from))
}

func (l *Log) way(used string, total time.Duration) *Way {
	way := &Way{Used: used, MS: total.Milliseconds()}
	for _, a := range l.tries {
		one := Try{Kind: a.kind, Result: a.result, MS: a.took.Milliseconds()}
		switch {
		case a.kind == used && a.result != Used:
			one.Result, one.MS = Used, time.Since(a.from).Milliseconds()
		case a.result == "" && used != "":
			one.Result, one.MS = Pending, max(l.from.Add(total).Sub(a.from), 0).Milliseconds()
		case a.result == "":
			one.Result, one.MS = Trying, time.Since(a.from).Milliseconds()
		}
		way.Tries = append(way.Tries, one)
	}
	return way
}
