package ways

import (
	"cmp"
	"context"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/platform/config"
)

const (
	// maxTunnels por no: um so nao pode encher este computador.
	maxTunnels = 64
	// recheckTunnel apanha os prazos que acabam sozinhos e os servicos que deixam de
	// estar expostos; uma mudanca no emparelhamento confere-se logo.
	recheckTunnel = 1500 * time.Millisecond
)

// Edge e a porta do nginx deste no para os fios: la so ha o canal direto, que pede o token
// para tudo. Pela 443 escolhia-se outro site pelo nome. Variavel so para os testes.
var Edge = config.TunnelAddress()

type tunnel struct {
	id     string
	medium string
	check  chan struct{}
}

// Tunnels sao os fios de bytes que outros nos abriram ate este pelo gateway, ou que
// este lhes abriu por estar atras de um NAT (ver behind). O
// nginx ve o pedido de dentro chegar deste backend: e o endereco e a porta de onde
// saiu que dizem por onde entrou, e nada no pedido os pode mudar.
type Tunnels struct {
	// Edge troca o nginx so deste no; vazio, o de todos. So os testes o mudam.
	Edge string
	mu   sync.Mutex
	open map[string]*tunnel // por endereco e porta de saida
}

// Has diz se a ligacao que o nginx viu chegar daqui e um destes fios. A porta sozinha
// nao chega: um aparelho da rede pode sair pela mesma.
func (t *Tunnels) Has(address, port string) bool { return t.Medium(address, port) != "" }

// Medium e o meio por onde o fio chegou; "" se a ligacao nao for um destes fios.
func (t *Tunnels) Medium(address, port string) string {
	ip, err := netip.ParseAddr(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if one := t.open[net.JoinHostPort(ip.Unmap().String(), port)]; one != nil {
		return one.medium
	}
	return ""
}

func leaving(edge net.Conn) string { return edge.LocalAddr().String() }

// Recheck confere ja todos (um emparelhamento mudou).
func (t *Tunnels) Recheck() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, one := range t.open {
		select {
		case one.check <- struct{}{}:
		default:
		}
	}
}

// Join liga ao nginx deste no; nil quando o no id ja tem ligacoes a mais.
func (t *Tunnels) Join(ctx context.Context, id string) (net.Conn, error) {
	return t.JoinBy(ctx, id, media.Gateway)
}

// JoinBy faz o mesmo para um fio que chega por outro meio.
func (t *Tunnels) JoinBy(ctx context.Context, id, medium string) (net.Conn, error) {
	t.mu.Lock()
	mine := 0
	for _, one := range t.open {
		if one.id == id {
			mine++
		}
	}
	t.mu.Unlock()
	if mine >= maxTunnels {
		return nil, nil
	}
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", cmp.Or(t.Edge, Edge))
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		t.open = map[string]*tunnel{}
	}
	t.open[leaving(conn)] = &tunnel{id: id, medium: medium, check: make(chan struct{}, 1)}
	return conn, nil
}

// Carry copia nos dois sentidos ate um lado fechar ou valid dizer que acabou.
func (t *Tunnels) Carry(edge net.Conn, peer io.ReadWriteCloser, valid func(context.Context) bool) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.mu.Lock()
	mine := t.open[leaving(edge)]
	t.mu.Unlock()
	defer func() {
		peer.Close()
		edge.Close()
		t.mu.Lock()
		delete(t.open, leaving(edge))
		t.mu.Unlock()
	}()
	go func() { _, _ = io.Copy(edge, peer); cancel() }()
	go func() { _, _ = io.Copy(peer, edge); cancel() }()
	// Revogado entre a assinatura conferida e o registo: Recheck ainda nao o via.
	for valid(ctx) {
		select {
		case <-ctx.Done():
			return
		case <-mine.check:
		case <-time.After(recheckTunnel):
		}
	}
}

// Drop desfaz um Join que nao chegou a servir.
func (t *Tunnels) Drop(edge net.Conn) {
	edge.Close()
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.open, leaving(edge))
}
