package punchtest

import (
	"net"
	"os"
	"time"
)

func (s *socket) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		s.mu.Lock()
		until := s.until
		s.mu.Unlock()
		var limit <-chan time.Time
		if !until.IsZero() {
			timer := time.NewTimer(time.Until(until))
			defer timer.Stop()
			limit = timer.C
		}
		select {
		case p := <-s.in:
			return copy(b, p.data), net.UDPAddrFromAddrPort(p.from), nil
		case <-s.closed:
			return 0, nil, net.ErrClosed
		case <-limit:
			return 0, nil, os.ErrDeadlineExceeded
		case <-s.wake:
		}
	}
}

func (s *socket) WriteTo(b []byte, to net.Addr) (int, error) {
	select {
	case <-s.closed:
		return 0, net.ErrClosed
	default:
	}
	s.net.send(s, b, to.(*net.UDPAddr).AddrPort())
	return len(b), nil
}

func (s *socket) Close() error { s.once.Do(func() { close(s.closed) }); return nil }

func (s *socket) LocalAddr() net.Addr { return &net.UDPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 5000} }

func (s *socket) SetDeadline(t time.Time) error { return s.SetReadDeadline(t) }

func (s *socket) SetReadDeadline(t time.Time) error {
	s.mu.Lock()
	s.until = t
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}

func (s *socket) SetWriteDeadline(time.Time) error { return nil }
