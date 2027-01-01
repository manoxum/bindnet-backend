package punch

import (
	"context"
	"errors"
	"maps"
	"net"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/punch/laps"
)

const (
	dialWait = 5 * time.Second
	// yield: quem espera pela ligacao do outro acaba por ligar tambem.
	yield = 3 * time.Second
)

// O que um furo que expira pode dizer a mais (ver errors.Is).
var (
	ErrOneWay    = errors.New("chegaram batidas de lá, mas a ligação não fechou")
	ErrOtherPort = errors.New("o outro lado respondeu por outra porta (NAT simétrico), mas a ligação não fechou")
)

func (t *target) failure(err error) error {
	switch {
	case t.elsewhere.Load():
		return errors.Join(err, ErrOtherPort)
	case t.got.Load():
		return errors.Join(err, ErrOneWay)
	}
	return err
}

// Seek bate a porta de to, de every() em every(), ate as batidas passarem nos dois
// sentidos, e liga; se o outro responder por outra porta, segue para essa. O outro lado pode ligar primeiro: essa chega por Accepted, e quem
// chama acaba esta com ctx.
func (s *Socket) Seek(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*Conn, error) {
	return s.seek(ctx, to, every, laps.Person)
}

// Again procura um par que se perdeu de vista, sem ninguem a espera.
func (s *Socket) Again(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*Conn, error) {
	return s.seek(ctx, to, every, laps.Known)
}

// Answer faz o mesmo a quem procura este no, com menos insistencia: ninguem provou que o
// endereco e dele.
func (s *Socket) Answer(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*Conn, error) {
	return s.seek(ctx, to, every, laps.Stranger)
}

// Introduced responde a quem um no emparelhado apresentou: uma volta so, como a estranhos, mas com
// conta propria, para os enderecos falsos da rede publica nao lhe gastarem a vez.
func (s *Socket) Introduced(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*Conn, error) {
	return s.seek(ctx, to, every, laps.Introduced)
}

func (s *Socket) seek(ctx context.Context, to netip.AddrPort, every func() time.Duration, why laps.Who) (*Conn, error) {
	t := &target{id: newNonce(), heard: make(chan heard, 1), why: why}
	s.mu.Lock()
	s.targets[to] = t
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		maps.DeleteFunc(s.targets, func(_ netip.AddrPort, one *target) bool { return one == t })
	}()
	sweeping, stop := context.WithCancel(ctx)
	defer stop()
	go s.sweep(sweeping, t, to)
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
		case from := <-t.heard:
			if from.at != to {
				to = from.at
				s.mu.Lock()
				s.targets[to] = t
				s.mu.Unlock()
			}
			if since.IsZero() {
				since = time.Now()
			}
			if from.mine || time.Since(since) > yield {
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
	return &Conn{quic: conn}, nil
}

// Why classifica um furo que nao se fez (ver path).
func Why(err error) string {
	switch {
	case errors.Is(err, ErrOneWay):
		return path.OneWay
	case errors.Is(err, ErrOtherPort):
		return path.OtherPort
	}
	return path.Silent
}
