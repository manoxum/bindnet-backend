package terminal

import (
	"context"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

// pulse guarda quando a pessoa deu o ultimo sinal. A saida do terminal nao conta:
// um "top" esquecido ficaria aberto para sempre.
type pulse struct{ last atomic.Int64 }

func (p *pulse) touch() { p.last.Store(time.Now().UnixNano()) }

func (p *pulse) quiet() time.Duration { return time.Since(time.Unix(0, p.last.Load())) }

func (v *visit) watchIdle(ctx context.Context) {
	ticker := time.NewTicker(max(v.idle/600, 10*time.Millisecond))
	defer ticker.Stop()
	warned := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		quiet := v.pulse.quiet()
		switch {
		case quiet >= v.idle:
			v.end(because("idle"))
			return
		case quiet >= v.idle-v.warning && !warned:
			warned = true
			v.notify(flow.Notice{Type: flow.TypeIdle, Seconds: int((v.idle - quiet).Seconds())})
		case quiet < v.idle-v.warning:
			warned = false
		}
	}
}
