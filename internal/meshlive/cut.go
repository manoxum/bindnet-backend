package meshlive

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
)

func (l *Live) enter(p *passage) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	mine := 0
	for other := range l.open {
		if other.held.ID == p.held.ID {
			mine++
		}
	}
	if mine >= maxPerPeer {
		return false
	}
	l.open[p] = struct{}{}
	return true
}

func (l *Live) leave(p *passage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.open, p)
}

// Recheck corta as que ja nao podem continuar. Sem resposta da base nada se corta: a
// volta seguinte tenta outra vez.
func (l *Live) Recheck(ctx context.Context) {
	l.mu.Lock()
	open := make([]*passage, 0, len(l.open))
	for p := range l.open {
		open = append(open, p)
	}
	l.mu.Unlock()
	ended := map[pairing.Held]bool{}
	for _, p := range open {
		end, known := ended[p.held]
		if !known {
			holds, err := l.pairings.Holds(ctx, p.held)
			end = err == nil && !holds
			ended[p.held] = end
		}
		if end {
			p.cut.Store(true)
			p.cancel()
		}
	}
}

// Run apanha o que ninguem avisa: um prazo que acaba, um servico que sai da malha. Sem
// ligacoes abertas nao pergunta nada.
func (l *Live) Run(ctx context.Context, interval time.Duration) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
			l.Recheck(ctx)
		}
	}
}

// whole fecha com o corte tambem o lado de quem pediu: um WebSocket so com meia ligacao
// fechada ficava contado como aberto ate o outro no a largar.
type whole struct {
	http.ResponseWriter
	ends context.Context
}

func (w whole) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w whole) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffered, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		context.AfterFunc(w.ends, func() { conn.Close() })
	}
	return conn, buffered, err
}
