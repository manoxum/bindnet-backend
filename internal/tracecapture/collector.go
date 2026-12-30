// Package tracecapture liga ao rasto (internal/trace) o que entra e sai do
// backend: as accoes do painel, os pedidos HTTP e as ligacoes dos aparelhos.
// So metadados. Quem regista nunca espera pela base de dados.
package tracecapture

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/trace"
)

const queueSize = 2048

// recorder e o que o coletor precisa do rasto (trace.Ledger).
type recorder interface {
	Record(context.Context, trace.Event) error
}

// Collector poe em fila e grava por ordem, numa so goroutine.
type Collector struct {
	ledger  recorder
	queue   chan trace.Event
	lost    atomic.Int64
	repeats repeats
	// enrich junta nomes e MAC; corre na goroutine que grava.
	enrich func(context.Context, *trace.Event)
}

func New(ledger recorder, enrich func(context.Context, *trace.Event)) *Collector {
	return &Collector{ledger: ledger, queue: make(chan trace.Event, queueSize), enrich: enrich}
}

// Add nunca bloqueia: com a fila cheia conta a perda, que tambem fica no rasto.
func (c *Collector) Add(e trace.Event) {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	if e.Source == "" {
		e.Source = "backend"
	}
	select {
	case c.queue <- e:
	default:
		c.lost.Add(1)
	}
}

// Report recebe o que o resto do backend conta fora de um pedido; as falhas
// que se repetem (sondagens, caminhos em baixo) juntam-se.
func (c *Collector) Report(e trace.Event) {
	if e.Source == "" {
		e.Source = "backend"
	}
	if e.Result != "ok" && !c.repeats.pass("report|"+e.Channel+"|"+e.Action+"|"+e.Object+"|"+e.IP+"|"+e.DeviceName, e, time.Now()) {
		return
	}
	c.Add(e)
}

// Run grava o que esta na fila ate o contexto acabar.
func (c *Collector) Run(ctx context.Context) {
	tick := time.NewTicker(repeatWindow / 4)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-c.queue:
			c.write(ctx, e)
		case now := <-tick.C:
			for _, e := range c.repeats.expired(now) {
				c.Add(e)
			}
		}
		if n := c.lost.Swap(0); n > 0 {
			c.write(ctx, trace.Event{Source: "backend", Channel: "trace", Action: "lost", Direction: trace.Local,
				Result: "failed", Reason: "fila cheia", Items: int(n)})
		}
	}
}

// write tenta tres vezes: uma base a reiniciar nao deve custar uma linha.
func (c *Collector) write(ctx context.Context, e trace.Event) {
	if c.enrich != nil {
		c.enrich(ctx, &e)
	}
	var err error
	for attempt := range 3 {
		if err = c.ledger.Record(ctx, e); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	log.Printf("[backend] rasto: acontecimento %s/%s perdido: %v", e.Channel, e.Action, err)
}
