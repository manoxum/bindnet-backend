package punch

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

// Uma ligacao custa memoria (uns 100 KB) desde o primeiro pacote, muito antes de se saber
// quem e. Por isso conta-se logo aqui, e so deixa de contar depois de apresentada.
const (
	// maxHalf ligacoes por apresentar de desconhecidos, e outras tantas de quem se espera:
	// uns nao tiram o lugar aos outros.
	maxHalf    = 8
	maxHalfPer = 3  // do mesmo IP
	maxKnocks  = 10 // por segundo
)

var errShut = errors.New("agora não se atende")

type turn struct {
	from     netip.Addr
	expected bool
}

// door conta as ligacoes que ainda nao se apresentaram.
type door struct {
	mu    sync.Mutex
	half  map[*turn]bool
	paces map[bool]*pace
}

func (d *door) enter(from netip.Addr, expected bool, now time.Time) (*turn, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.half == nil {
		d.half, d.paces = map[*turn]bool{}, map[bool]*pace{true: {burst: maxKnocks}, false: {burst: maxKnocks}}
	}
	all, same := 0, 0
	for one := range d.half {
		if one.expected == expected {
			if all++; one.from == from {
				same++
			}
		}
	}
	if all >= maxHalf || same >= maxHalfPer || !d.paces[expected].allow(now) {
		return nil, false
	}
	t := &turn{from, expected}
	d.half[t] = true
	return t, true
}

func (d *door) leave(t *turn) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.half, t)
}

type turnKey struct{}

// admit decide antes de o QUIC gastar seja o que for com quem liga.
func (s *Socket) admit(ctx context.Context, info *quic.ClientInfo) (context.Context, error) {
	from := addrPort(info.RemoteAddr)
	expected := s.expected(from)
	if !info.AddrVerified || !expected && !s.Listening() {
		return nil, errShut
	}
	t, ok := s.door.enter(from.Addr(), expected, time.Now())
	if !ok {
		return nil, errShut
	}
	context.AfterFunc(ctx, func() { s.door.leave(t) }) // tambem se o aperto de mao falhar
	return context.WithValue(ctx, turnKey{}, t), nil
}

// welcome entrega uma ligacao pronta; o lugar dela so vaga depois de apresentada.
func (s *Socket) welcome(conn *quic.Conn) {
	s.Accepted(&Conn{conn})
	if t, ok := conn.Context().Value(turnKey{}).(*turn); ok {
		s.door.leave(t)
	}
}
