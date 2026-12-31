package punch

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"
)

const (
	dialWait = 5 * time.Second
	// yield: quem espera pela ligacao do outro acaba por ligar tambem.
	yield = 3 * time.Second
)

// O que um furo que expira pode dizer a mais (ver errors.Is).
var (
	ErrOneWay    = errors.New("chegaram batidas de lá, mas a ligação não fechou")
	ErrOtherPort = errors.New("o outro lado respondeu por outra porta (NAT simétrico)")
)

func (t *target) failure(err error) error {
	switch {
	case t.got.Load():
		return errors.Join(err, ErrOneWay)
	case t.elsewhere.Load():
		return errors.Join(err, ErrOtherPort)
	}
	return err
}

// Seek bate a porta de to, de every() em every(), ate as batidas passarem nos dois
// sentidos, e liga. O outro lado pode ligar primeiro: essa chega por Accepted, e quem
// chama acaba esta com ctx.
func (s *Socket) Seek(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*Conn, error) {
	t := &target{id: newNonce(), heard: make(chan bool, 1)}
	s.mu.Lock()
	s.targets[to] = t
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.targets[to] == t {
			delete(s.targets, to)
		}
	}()
	var since time.Time
	for {
		s.send(knock{kind: ask, mine: t.id}.bytes(), to)
		next := time.NewTimer(every())
		select {
		case <-ctx.Done():
			next.Stop()
			return nil, t.failure(ctx.Err())
		case <-s.ctx.Done():
			next.Stop()
			return nil, net.ErrClosed
		case mine := <-t.heard:
			if since.IsZero() {
				since = time.Now()
			}
			if mine || time.Since(since) > yield {
				if conn, err := s.dial(ctx, to); err == nil {
					next.Stop()
					return conn, nil
				}
			}
			select {
			case <-next.C:
			case <-ctx.Done():
			}
		case <-next.C:
		}
	}
}

func (s *Socket) dial(ctx context.Context, to netip.AddrPort) (*Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialWait)
	defer cancel()
	conn, err := s.quic.Dial(ctx, net.UDPAddrFromAddrPort(to), client(), config())
	if err != nil {
		return nil, err
	}
	return &Conn{conn}, nil
}
