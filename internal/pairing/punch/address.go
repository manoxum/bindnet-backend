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
	// otherHost e outro endereco do mesmo fornecedor do servidor que se usa sem se escolher
	// nenhum: compara-se com ele a porta de fora. otherPort e o recurso se ele nao responder;
	// ha redes que deitam fora o UDP para a porta 53.
	otherHost = "turn.cloudflare.com"
	otherPort = 53
	// recheck: de quanto em quanto tempo se volta a ver um NAT que nao se viu estavel.
	recheck = 5 * time.Minute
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

// Servers sao os enderecos do servidor STUN. Os seguintes servem para ver se o NAT muda de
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
		if others, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", otherHost); err == nil && len(others) > 0 && others[0].Unmap() != found[0].Addr() {
			found = append(found, netip.AddrPortFrom(others[0].Unmap(), uint16(port)))
		}
		found = append(found, netip.AddrPortFrom(found[0].Addr(), otherPort))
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
	s.checked.Store(time.Now().UnixNano())
	if len(servers) < 2 {
		return false, false
	}
	first, err := s.Address(ctx, servers[0])
	if err != nil {
		return false, false
	}
	// O primeiro que responder chega: sem segunda resposta nunca se varria (ver Steady).
	for _, other := range servers[1:] {
		second, err := s.Address(ctx, other)
		if err != nil {
			continue
		}
		s.steady.Store(first == second)
		return first != second, true
	}
	return false, false
}

// Stale: nao se sabe se o NAT e estavel e ha muito que nao se pergunta. Uma falha ou um
// "outra porta" passageiros nao podem deixar este lado sem varrer para sempre.
func (s *Socket) Stale() bool {
	return !s.steady.Load() && time.Since(time.Unix(0, s.checked.Load())) > recheck
}
