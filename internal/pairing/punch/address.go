package punch

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"time"

	"bindnet/backend/internal/remotecontrol/stun"
)

const (
	askEach  = 400 * time.Millisecond
	askTotal = 2 * time.Second
	// otherPort e a segunda porta do servidor que se usa sem se escolher nenhum.
	otherPort = 53
)

// ErrSilent: nem o servidor STUN responde.
var ErrSilent = errors.New("o servidor STUN não respondeu: esta rede pode não deixar passar UDP")

func (s *Socket) answered(id [stun.IDSize]byte, packet []byte) {
	s.mu.Lock()
	wait := s.asked[id]
	s.mu.Unlock()
	if found, ok := stun.Mapped(packet, id[:]); ok && wait != nil {
		select {
		case wait <- found:
		default:
		}
	}
}

// Address pergunta a server por que endereco e porta ve este socket.
func (s *Socket) Address(ctx context.Context, server netip.AddrPort) (netip.AddrPort, error) {
	var id [stun.IDSize]byte
	if _, err := rand.Read(id[:]); err != nil {
		return netip.AddrPort{}, err
	}
	wait := make(chan netip.AddrPort, 1)
	s.mu.Lock()
	s.asked[id] = wait
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.asked, id)
	}()
	end := time.NewTimer(askTotal)
	defer end.Stop()
	for {
		s.send(stun.Query(id), server)
		select {
		case found := <-wait:
			return found, nil
		case <-time.After(askEach):
		case <-end.C:
			return netip.AddrPort{}, ErrSilent
		case <-ctx.Done():
			return netip.AddrPort{}, ctx.Err()
		case <-s.ctx.Done():
			return netip.AddrPort{}, net.ErrClosed
		}
	}
}

// Servers sao os enderecos do servidor STUN. O segundo serve para ver se o NAT muda de
// porta com o destino (ver Changes).
func Servers(ctx context.Context, server string) ([]netip.AddrPort, error) {
	host, text, err := net.SplitHostPort(server)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(text, 10, 16)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil || len(ips) == 0 {
		return nil, ErrSilent
	}
	found := []netip.AddrPort{}
	for _, ip := range ips {
		found = append(found, netip.AddrPortFrom(ip.Unmap(), uint16(port)))
	}
	if len(found) == 1 && server == stun.Default {
		found = append(found, netip.AddrPortFrom(ips[0].Unmap(), otherPort))
	}
	return found, nil
}

// Changes diz se o NAT deste computador da outra porta a cada destino (simetrico): o
// endereco que o STUN mostra nao e o que o outro no veria. Na duvida, false.
func (s *Socket) Changes(ctx context.Context, servers []netip.AddrPort) bool {
	changes, known := s.Mapping(ctx, servers)
	return known && changes
}

// Mapping diz o mesmo e se foi possivel sabe-lo.
func (s *Socket) Mapping(ctx context.Context, servers []netip.AddrPort) (changes, known bool) {
	if len(servers) < 2 {
		return false, false
	}
	first, err := s.Address(ctx, servers[0])
	if err != nil {
		return false, false
	}
	second, err := s.Address(ctx, servers[1])
	if err != nil {
		return false, false
	}
	s.steady.Store(first == second)
	return first != second, true
}
