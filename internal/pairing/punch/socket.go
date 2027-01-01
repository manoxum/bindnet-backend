// Package punch liga dois computadores pela internet sem ninguem pelo meio, quando cada
// um sabe o endereco e a porta por onde a internet ve o outro. E um so socket UDP: pergunta
// ao servidor STUN por onde o veem (o endereco que se mostra), bate a porta do outro para o
// NAT deste deixar entrar o que de la vier, e leva o QUIC. Se fossem sockets diferentes o
// NAT dava-lhes portas diferentes, e o endereco mostrado nao servia.
//
// Nao sabe nada de emparelhamentos: quem decide o que passa pela ligacao e meet.
package punch

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/pairing/punch/laps"
	"bindnet/backend/internal/remotecontrol/stun"

	"github.com/quic-go/quic-go"
)

// maxReplies por segundo a quem nao se espera.
const maxReplies = 20

// Socket atende e procura outros nos. Preenche-se antes de Start.
type Socket struct {
	// Listening: agora atende-se tambem quem nao se espera (o endereco esta a vista).
	Listening func() bool
	// Known: ja ha emparelhamento com quem esta neste endereco.
	Known func(netip.AddrPort) bool
	// Accepted recebe as ligacoes que os outros abrem; volta depois de as apresentar.
	Accepted func(*Conn)
	// Phone diz se uma batida assinada e de um telefone emparelhado; nil recusa todas.
	Phone func(from netip.AddrPort, mine, tag [16]byte) bool

	door   door
	quic   *quic.Transport
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	targets map[netip.AddrPort]*target
	asked   map[[stun.IDSize]byte]chan netip.AddrPort
	replies pace // so o le o ciclo de read

	steady   atomic.Bool   // ver Steady
	checked  atomic.Int64  // ver Stale
	sweeping chan struct{} // a vez de varrer
	eager    atomic.Int32  // procuras deste lado a varrer ou a espera
	laps     laps.Count
}

// Start poe o socket a trabalhar sobre conn, que passa a ser dele.
func (s *Socket) Start(conn net.PacketConn) error {
	certificate, err := server()
	if err != nil {
		return err
	}
	s.targets, s.asked, s.replies.burst = map[netip.AddrPort]*target{}, map[[stun.IDSize]byte]chan netip.AddrPort{}, maxReplies
	s.sweeping = make(chan struct{}, 1)
	s.ctx, s.cancel = context.WithCancel(context.Background())
	// Pede-se sempre primeiro que provem o endereco, sem guardar nada: um falso nao ocupa lugar.
	s.quic = &quic.Transport{Conn: conn, VerifySourceAddress: func(net.Addr) bool { return true }, ConnContext: s.admit}
	listener, err := s.quic.Listen(certificate, config())
	if err != nil {
		s.cancel()
		return err
	}
	go s.read()
	go func() {
		for {
			conn, err := listener.Accept(s.ctx)
			if err != nil {
				return
			}
			go s.welcome(conn)
		}
	}()
	return nil
}

// Close acaba tudo.
func (s *Socket) Close() {
	s.cancel()
	_ = s.quic.Close()
	_ = s.quic.Conn.Close()
}

// Port e a porta deste computador.
func (s *Socket) Port() int { return int(addrPort(s.quic.Conn.LocalAddr()).Port()) }

func (s *Socket) expected(from netip.AddrPort) bool {
	s.mu.Lock()
	seeking := s.seeks(from, nil) != nil
	s.mu.Unlock()
	return seeking || s.Known(from)
}

func (s *Socket) read() {
	packet := make([]byte, 1500)
	for {
		size, from, err := s.quic.ReadNonQUICPacket(s.ctx, packet)
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if k, ok := readKnock(packet[:size]); ok {
			s.knocked(addrPort(from), k)
		} else if id, ok := stun.AnswerID(packet[:size]); ok {
			s.answered(id, packet[:size])
		}
	}
}

func (s *Socket) send(packet []byte, to netip.AddrPort) {
	_, _ = s.quic.WriteTo(packet, net.UDPAddrFromAddrPort(to))
}

func addrPort(address net.Addr) netip.AddrPort {
	udp, ok := address.(*net.UDPAddr)
	if !ok {
		return netip.AddrPort{}
	}
	at := udp.AddrPort()
	return netip.AddrPortFrom(at.Addr().Unmap(), at.Port())
}

// Listen abre o UDP em port ou, se estiver ocupada, noutra qualquer.
func Listen(port int) (net.PacketConn, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil && port != 0 {
		conn, err = net.ListenUDP("udp4", nil)
	}
	return conn, err
}
