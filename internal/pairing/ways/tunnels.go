package ways

import (
	"context"
	"io"
	"net"
	"sync"
	"time"
)

const (
	// maxTunnels por no: um so nao pode encher este computador.
	maxTunnels = 64
	// recheckTunnel apanha os prazos que acabam sozinhos; uma mudanca confere-se logo.
	recheckTunnel = 30 * time.Second
)

// Edge e o nginx deste no visto do backend. Variavel so para os testes.
var Edge = "nginx:443"

type tunnel struct {
	id    string
	check chan struct{}
}

// Tunnels sao os fios de bytes que outros nos abriram ate este pelo gateway. O
// nginx ve o pedido de dentro chegar deste backend: e a porta de onde saiu que diz
// por onde entrou, e nada no pedido a pode mudar.
type Tunnels struct {
	mu   sync.Mutex
	open map[string]*tunnel // por porta de saida
}

// Has diz se a ligacao que o nginx viu sair desta porta e um destes fios.
func (t *Tunnels) Has(port string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return port != "" && t.open[port] != nil
}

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
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", Edge)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(conn.LocalAddr().String())
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		t.open = map[string]*tunnel{}
	}
	t.open[port] = &tunnel{id: id, check: make(chan struct{}, 1)}
	return conn, nil
}

// Carry copia nos dois sentidos ate um lado fechar ou valid dizer que acabou.
func (t *Tunnels) Carry(edge net.Conn, peer io.ReadWriteCloser, valid func(context.Context) bool) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, port, _ := net.SplitHostPort(edge.LocalAddr().String())
	t.mu.Lock()
	mine := t.open[port]
	t.mu.Unlock()
	defer func() {
		peer.Close()
		edge.Close()
		t.mu.Lock()
		delete(t.open, port)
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
	_, port, _ := net.SplitHostPort(edge.LocalAddr().String())
	edge.Close()
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.open, port)
}
