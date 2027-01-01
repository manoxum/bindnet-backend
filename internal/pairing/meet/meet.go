// Package meet emparelha dois Bindnets que so tem o «Endereço P2P» um do outro, e mantem
// a ligacao direta entre eles depois disso, sem gateway nenhum.
//
// Uma pessoa cola o endereco do outro (meetings.go) e punch abre o caminho; se o NAT do
// outro lado nao deixar entrar, a outra pessoa cola tambem o deste. Ja ligados, cada um diz
// quem e, sem o provar (link.go), e por ali so passam os passos de um emparelhamento
// (serve.go): o pedido aceita-se e o codigo compara-se como em qualquer outro. Emparelhados,
// a ligacao so se usa depois de o TLS dos dois nos provar quem la esta (bind.go), e o
// endereco fica guardado para a voltar a abrir (kept.go).
//
// Com a «Internet direta» desligada nada disto existe: nem o socket se abre.
package meet

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/netip"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/behind"
	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/meet/greet"
	"bindnet/backend/internal/pairing/meet/phones"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/punch"
)

const (
	// shownFor: sem ninguem a ver o endereco deixa-se de atender quem nao se espera.
	shownFor = 90 * time.Second
	// refresh segura no NAT a porta que se mostrou.
	refresh  = 20 * time.Second
	lookEach = time.Second
	serverAt = 5 * time.Second
)

// ErrOff: a internet direta esta desligada neste computador.
var ErrOff = errors.New("a «Internet direta» está desligada neste computador; ligue-a nas definições para usar o endereço P2P")

// Service encontra outros nos pela internet direta.
type Service struct {
	*node.Node
	Behind *behind.Behind
	// Issue envia o pedido pelo canal address.
	Issue func(ctx context.Context, address string, extra []string, terms model.Terms) (model.Pairing, error)
	// Server e o servidor STUN em uso; "" com a internet direta desligada.
	Server func(context.Context) (string, error)
	// End cancela um pedido que foi parar a quem nao tem o ID procurado.
	End func(ctx context.Context, id string) error
	// Via procura um ID pelos nos ja emparelhados; nil sem isso.
	Via func(ctx context.Context, id string, own netip.AddrPort) (stream io.ReadWriteCloser, at netip.AddrPort, relays bool, err error)
	// Listen abre o socket, se puder na porta port, e Resolve da os enderecos do
	// servidor. Tune afina a procura pelo ID. So os testes os mudam.
	Listen  func(port int) (net.PacketConn, error)
	Resolve func(ctx context.Context, server string) ([]netip.AddrPort, error)
	Tune    func(*byid.Finder)

	opening sync.Mutex // um socket de cada vez

	mu       sync.Mutex
	socket   *punch.Socket
	server   string
	own      netip.AddrPort
	shown    time.Time
	ready    sync.Once
	meetings map[string]*meeting
	links    map[*link]bool
	kept     kept
	seeking  map[string]context.CancelFunc // emparelhamentos a voltar a ligar
	arrivals greet.Pace
	phones   phones.Book
	finder   *byid.Finder // procura pelo ID (ver view.go)
}

// open da o socket, abrindo-o se for preciso, e o servidor em uso.
func (s *Service) open(ctx context.Context) (*punch.Socket, string, error) {
	s.defaults()
	s.opening.Lock()
	defer s.opening.Unlock()
	server, err := s.Server(ctx)
	if err != nil {
		return nil, "", err
	}
	if server == "" {
		return nil, "", ErrOff
	}
	s.mu.Lock()
	socket, port := s.socket, s.kept.Port
	s.server = server
	s.mu.Unlock()
	if socket != nil {
		return socket, server, nil
	}
	conn, err := s.Listen(port)
	if err != nil {
		return nil, "", err
	}
	socket = &punch.Socket{Listening: s.listening, Known: s.known, Accepted: s.accepted, Phone: s.phones.Knock}
	if err := socket.Start(conn); err != nil {
		conn.Close()
		return nil, "", err
	}
	s.mu.Lock()
	s.socket = socket
	s.mu.Unlock()
	return socket, server, nil
}

// checkNAT ve se o NAT deste computador e simetrico: para o diario, para o furo (punch.Steady)
// e para quem procura (m, se houver).
func (s *Service) checkNAT(ctx context.Context, m *meeting) {
	if socket, server, err := s.open(ctx); err != nil {
		return
	} else if servers, err := s.Resolve(ctx, server); err == nil {
		changes, known := socket.Mapping(ctx, servers)
		log.Printf("[backend] pelo ID: NAT deste computador: outra porta a cada destino: %t (sabido: %t)", changes, known)
		if m != nil && changes {
			s.change(m, func() { m.symmetric = true })
		}
	}
}

// Look da o endereco por onde a internet ve este computador.
func (s *Service) Look(ctx context.Context) (netip.AddrPort, error) {
	socket, server, err := s.open(ctx)
	if err != nil {
		return netip.AddrPort{}, err
	}
	servers, err := s.Resolve(ctx, server)
	if err != nil {
		return netip.AddrPort{}, err
	}
	own, err := socket.Address(ctx, servers[0])
	if err == nil {
		s.mu.Lock()
		moved := s.own != own
		s.own = own
		s.mu.Unlock()
		if moved || socket.Stale() {
			go s.checkNAT(context.WithoutCancel(ctx), nil)
		}
	}
	return own, err
}
