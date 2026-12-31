package dhttest

import (
	"net"
	"net/netip"
	"sync"
)

type datagram struct {
	data []byte
	from netip.AddrPort
}

type conn struct {
	net.PacketConn
	network *Network
	at      netip.AddrPort
	in      chan datagram
	closed  chan struct{}
	once    sync.Once
}

// Listen abre um socket que a DHT ve em at.
func (n *Network) Listen(at netip.AddrPort) net.PacketConn {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := &conn{network: n, at: at, in: make(chan datagram, 256), closed: make(chan struct{})}
	n.clients[at] = c
	return c
}

func (c *conn) WriteTo(data []byte, to net.Addr) (int, error) {
	c.network.mu.Lock()
	defer c.network.mu.Unlock()
	target := to.(*net.UDPAddr).AddrPort()
	if out := c.network.answer(c.at, target, data); out != nil {
		select {
		case c.in <- datagram{out, target}:
		default:
		}
	}
	return len(data), nil
}

func (c *conn) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case d := <-c.in:
		return copy(b, d.data), net.UDPAddrFromAddrPort(d.from), nil
	case <-c.closed:
		return 0, nil, net.ErrClosed
	}
}

func (c *conn) Close() error { c.once.Do(func() { close(c.closed) }); return nil }
