package stun

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	cookie     = 0x2112A442
	askEach    = 400 * time.Millisecond
	askTotal   = 2 * time.Second
	addressFor = 90 * time.Second
)

var errSilent = errors.New("o servidor STUN não respondeu: esta rede pode não deixar passar UDP")

// Finder diz por que endereco e porta a internet ve este computador. A porta e a do
// socket, que por isso fica aberto enquanto alguem pergunta; nao le mais nada dele.
type Finder struct {
	mu     sync.Mutex
	conn   net.Conn
	server string
	idle   *time.Timer
}

// Find pergunta ao servidor; "" com o STUN desligado.
func (f *Finder) Find(ctx context.Context, server string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conn != nil && f.server != server {
		f.drop()
	}
	if server == "" {
		return "", nil
	}
	if f.conn == nil {
		conn, err := (&net.Dialer{Timeout: askTotal}).DialContext(ctx, "udp4", server)
		if err != nil {
			return "", errSilent
		}
		f.conn, f.server = conn, server
		f.idle = time.AfterFunc(addressFor, func() { f.expire(conn) })
	}
	f.idle.Reset(addressFor)
	address, err := ask(ctx, f.conn)
	if err != nil {
		f.drop() // noutra rede o socket antigo ja nao serve
	}
	return address, err
}

func (f *Finder) expire(conn net.Conn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conn == conn {
		f.drop()
	}
}

func (f *Finder) drop() {
	f.idle.Stop()
	_ = f.conn.Close()
	f.conn = nil
}

func ask(ctx context.Context, conn net.Conn) (string, error) {
	query := make([]byte, 20)
	binary.BigEndian.PutUint16(query, 1) // BINDING
	binary.BigEndian.PutUint32(query[4:], cookie)
	if _, err := rand.Read(query[8:]); err != nil {
		return "", err
	}
	answer := make([]byte, 1500)
	for end := time.Now().Add(askTotal); time.Now().Before(end) && ctx.Err() == nil; {
		if _, err := conn.Write(query); err != nil {
			return "", errSilent
		}
		_ = conn.SetReadDeadline(time.Now().Add(askEach))
		for {
			size, err := conn.Read(answer)
			if err != nil {
				break
			}
			if found, ok := mapped(answer[:size], query[8:]); ok {
				return found.String(), nil
			}
		}
	}
	return "", errSilent
}

// mapped le o endereco (XOR-MAPPED-ADDRESS, RFC 8489) da resposta a esta pergunta.
func mapped(packet, id []byte) (netip.AddrPort, bool) {
	none := netip.AddrPort{}
	if len(packet) < 20 || binary.BigEndian.Uint16(packet) != 0x0101 || binary.BigEndian.Uint32(packet[4:]) != cookie ||
		!bytes.Equal(packet[8:20], id) || int(binary.BigEndian.Uint16(packet[2:])) != len(packet)-20 {
		return none, false
	}
	for rest := packet[20:]; len(rest) >= 4; {
		kind, size := binary.BigEndian.Uint16(rest), int(binary.BigEndian.Uint16(rest[2:]))
		if len(rest) < 4+size {
			return none, false
		}
		if value := rest[4 : 4+size]; kind == 0x0020 && size == 8 && value[1] == 1 {
			ip := binary.BigEndian.Uint32(value[4:]) ^ cookie
			port := binary.BigEndian.Uint16(value[2:]) ^ cookie>>16
			return netip.AddrPortFrom(netip.AddrFrom4([4]byte{byte(ip >> 24), byte(ip >> 16), byte(ip >> 8), byte(ip)}), port), true
		}
		rest = rest[min(len(rest), 4+(size+3)/4*4):]
	}
	return none, false
}
