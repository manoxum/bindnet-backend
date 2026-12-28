// Package punchtest e uma internet inteira em memoria, com NAT de varios feitios e um
// servidor STUN: os ensaios de punch e meet nunca mandam um pacote para fora do processo.
package punchtest

import (
	"encoding/binary"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Kind e o feitio de um NAT.
type Kind int

const (
	// Open entrega tudo o que chega a uma porta aberta.
	Open Kind = iota
	// Restricted so deixa entrar de um endereco e porta para onde ja se mandou.
	Restricted
	// Symmetric faz o mesmo e usa outra porta para cada destino.
	Symmetric
)

// Internet entrega pacotes entre os sockets que se abrem nela.
type Internet struct {
	mu   sync.Mutex
	nats map[netip.Addr]*nat
	stun map[netip.AddrPort]bool
	// Strangers conta os pacotes que um NAT nao deixou entrar.
	Strangers int
}

type nat struct {
	kind  Kind
	next  uint16
	ports map[uint16]*socket
	out   map[way]uint16 // porta de fora de cada socket (e destino, se for simetrico)
	sent  map[passage]bool
}

type way struct {
	from *socket
	to   netip.AddrPort
}

type passage struct {
	port uint16
	to   netip.AddrPort
}

// New faz uma internet com servidores STUN nesses enderecos.
func New(servers ...string) *Internet {
	n := &Internet{nats: map[netip.Addr]*nat{}, stun: map[netip.AddrPort]bool{}}
	for _, server := range servers {
		n.stun[netip.MustParseAddrPort(server)] = true
	}
	return n
}

// Listen abre um socket atras do NAT com o endereco publico public.
func (n *Internet) Listen(public string, kind Kind) net.PacketConn {
	n.mu.Lock()
	defer n.mu.Unlock()
	address := netip.MustParseAddr(public)
	if n.nats[address] == nil {
		n.nats[address] = &nat{kind: kind, next: 40000, ports: map[uint16]*socket{}, out: map[way]uint16{}, sent: map[passage]bool{}}
	}
	made := &socket{net: n, at: address, in: make(chan packet, 4096), closed: make(chan struct{}), wake: make(chan struct{}, 1)}
	// Reaberto na mesma porta do computador, o NAT ainda se lembra dele.
	for key, port := range n.nats[address].out {
		select {
		case <-key.from.closed:
			delete(n.nats[address].out, key)
			n.nats[address].out[way{made, key.to}], n.nats[address].ports[port] = port, made
		default:
		}
	}
	return made
}

func (n *Internet) send(from *socket, data []byte, to netip.AddrPort) {
	n.mu.Lock()
	defer n.mu.Unlock()
	mine := n.nats[from.at]
	key := way{from: from}
	if mine.kind == Symmetric {
		key.to = to
	}
	port := mine.out[key]
	if port == 0 {
		mine.next++
		port = mine.next
		mine.out[key], mine.ports[port] = port, from
	}
	mine.sent[passage{port, to}] = true
	source := netip.AddrPortFrom(from.at, port)
	if n.stun[to] {
		if len(data) == 20 {
			from.give(packet{Mapped(data, source), to})
		}
		return
	}
	theirs := n.nats[to.Addr()]
	if theirs == nil || theirs.ports[to.Port()] == nil {
		return
	}
	if theirs.kind != Open && !theirs.sent[passage{to.Port(), source}] {
		n.Strangers++
		return
	}
	theirs.ports[to.Port()].give(packet{append([]byte{}, data...), source})
}

// Mapped e a resposta de um servidor STUN a query, vinda de seen.
func Mapped(query []byte, seen netip.AddrPort) []byte {
	out := append([]byte{1, 1, 0, 12}, query[4:20]...)
	ip := seen.Addr().As4()
	out = append(out, 0, 0x20, 0, 8, 0, 1)
	out = binary.BigEndian.AppendUint16(out, seen.Port()^0x2112)
	return binary.BigEndian.AppendUint32(out, binary.BigEndian.Uint32(ip[:])^0x2112A442)
}

type packet struct {
	data []byte
	from netip.AddrPort
}

type socket struct {
	net    *Internet
	at     netip.Addr
	in     chan packet
	once   sync.Once
	closed chan struct{}
	wake   chan struct{}
	mu     sync.Mutex
	until  time.Time
}

func (s *socket) give(p packet) {
	select {
	case s.in <- p:
	default: // a fila cheia perde pacotes, como na internet
	}
}
