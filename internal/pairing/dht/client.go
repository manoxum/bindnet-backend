package dht

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

// answerWait e o que se espera por cada no.
const answerWait = 1500 * time.Millisecond

var errSilent = errors.New("sem resposta")

type waiting struct {
	from netip.AddrPort
	got  chan reply
}

// Client fala com a DHT por um socket so seu.
type Client struct {
	conn net.PacketConn
	id   Hash
	wait time.Duration

	mu    sync.Mutex
	asked map[string]waiting
}

// New poe o cliente a trabalhar sobre conn, que passa a ser dele.
func New(conn net.PacketConn) *Client {
	c := &Client{conn: conn, wait: answerWait, asked: map[string]waiting{}}
	_, _ = rand.Read(c.id[:])
	go c.read()
	return c
}

// Close fecha o socket.
func (c *Client) Close() { _ = c.conn.Close() }

func (c *Client) read() {
	packet := make([]byte, 4096)
	for {
		size, from, err := c.conn.ReadFrom(packet)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		udp, ok := from.(*net.UDPAddr)
		if err != nil || !ok {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		transaction, r, ok := readReply(packet[:size])
		if !ok {
			continue // tambem as perguntas de outros: nao se responde a ninguem
		}
		at := udp.AddrPort()
		c.mu.Lock()
		w, found := c.asked[transaction]
		c.mu.Unlock()
		if found && w.from == netip.AddrPortFrom(at.Addr().Unmap(), at.Port()) {
			select {
			case w.got <- r:
			default:
			}
		}
	}
}

func (c *Client) query(ctx context.Context, to netip.AddrPort, method string, arguments map[string]any) (reply, error) {
	var number [4]byte
	_, _ = rand.Read(number[:])
	transaction, got := string(number[:]), make(chan reply, 1)
	c.mu.Lock()
	c.asked[transaction] = waiting{to, got}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.asked, transaction)
	}()
	arguments["id"] = c.id[:]
	message := Encode(map[string]any{"t": transaction, "y": "q", "q": method, "a": arguments, "ro": 1})
	if _, err := c.conn.WriteTo(message, net.UDPAddrFromAddrPort(to)); err != nil {
		return reply{}, err
	}
	select {
	case r := <-got:
		return r, nil
	case <-time.After(c.wait):
		return reply{}, errSilent
	case <-ctx.Done():
		return reply{}, ctx.Err()
	}
}
