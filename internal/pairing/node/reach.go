package node

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
)

// locateCooldown evita varrer a rede a cada ciclo.
const locateCooldown = 5 * time.Minute

type Reach struct {
	mu       sync.Mutex
	failing  map[string]bool
	behind   map[string]bool
	heard    map[string]time.Time
	lastScan time.Time
}

// Set regista se o canal falha e devolve o estado anterior.
func (r *Reach) Set(id string, failing bool) (was bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failing == nil {
		r.failing = map[string]bool{}
	}
	was = r.failing[id]
	if failing {
		r.failing[id] = true
	} else {
		delete(r.failing, id)
	}
	return was
}

func (r *Reach) IsFailing(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failing[id]
}

// Seen guarda com que endereco o outro no ve este. Se nao for deste computador, ha um
// NAT pelo meio e o outro nao consegue ligar para ca. Sem endereco nada se aprende.
func (r *Reach) Seen(id, address string) {
	ip := net.ParseIP(address)
	if ip == nil {
		return
	}
	own := netaddr.IsHostOwn(ip)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.behind == nil {
		r.behind = map[string]bool{}
	}
	r.behind[id] = !own
}

// Behind diz se este computador esta atras de um NAT para esse no.
func (r *Reach) Behind(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.behind[id]
}

// started: acabado de arrancar, ainda nao se sabe quem liga para ca.
var started atomic.Int64

func init() { Restarted(0) }

// Settled diz se ja passou tempo que chegasse para o outro no ter ligado.
func Settled() bool { return time.Since(time.Unix(0, started.Load())) > heardFor }

// Restarted poe este no como acabado de arrancar ha age. So para os testes.
func Restarted(age time.Duration) { started.Store(time.Now().Add(-age).UnixNano()) }

// heardFor: o outro no pergunta por este de poucos em poucos segundos.
const heardFor = time.Minute

// Heard guarda que o outro no ligou para ca sem usar as ligacoes que este lhe abre.
func (r *Reach) Heard(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.heard == nil {
		r.heard = map[string]time.Time{}
	}
	r.heard[id] = time.Now()
}

type opened struct{}

// ByOpened marca o que o outro no pede por uma ligacao que foi este a abrir: nao prova
// que ele chegue ca sozinho.
func ByOpened(ctx context.Context) context.Context { return context.WithValue(ctx, opened{}, true) }

// IsByOpened diz se o pedido traz essa marca.
func IsByOpened(ctx context.Context) bool { return ctx.Value(opened{}) != nil }

// Forget poe o que se sabia deste no como ao arrancar. So para os testes.
func (r *Reach) Forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.heard, id)
	delete(r.behind, id)
}

// HeardLately diz se isso aconteceu ha pouco.
func (r *Reach) HeardLately(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Since(r.heard[id]) < heardFor
}

// Due diz se ja pode varrer a rede de novo, e marca a varredura.
func (r *Reach) Due(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Sub(r.lastScan) < locateCooldown {
		return false
	}
	r.lastScan = now
	return true
}
