package punch

import (
	"context"
	"net"
	"net/netip"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
)

// deaf so ouve o Retry: prova o endereco e deixa o aperto de mao a meio.
type deaf struct {
	net.PacketConn
	mute atomic.Bool
}

func (d *deaf) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		n, from, err := d.PacketConn.ReadFrom(b)
		if err != nil || n > 0 && b[0]&0xF0 == 0xF0 {
			return n, from, err
		}
	}
}

func (d *deaf) WriteTo(b []byte, to net.Addr) (int, error) {
	if d.mute.Load() {
		return len(b), nil
	}
	return d.PacketConn.WriteTo(b, to)
}

func used() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return (m.HeapInuse + m.StackInuse) >> 20
}

// Duas mil ligacoes a meio nao gastam a memoria deste computador, atenda-se ou nao quem
// liga, nem que venham do endereco de quem se espera; e quem se espera continua a entrar.
func TestHalfOpenConnectionsAreFew(t *testing.T) {
	for name, c := range map[string]struct{ listening, known bool }{"fechado": {}, "a vista": {listening: true}, "de quem se espera": {known: true}} {
		t.Run(name, func(t *testing.T) {
			conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			friend, came := &Socket{Listening: func() bool { return false }, Known: func(netip.AddrPort) bool { return false }, Accepted: func(*Conn) {}}, make(chan *Conn, 8)
			own, err := net.ListenPacket("udp4", "127.0.0.2:0")
			if err != nil {
				t.Fatal(err)
			}
			if err := friend.Start(own); err != nil {
				t.Fatal(err)
			}
			defer friend.Close()
			s := &Socket{Listening: func() bool { return c.listening }, Accepted: func(c *Conn) { came <- c }, Known: func(at netip.AddrPort) bool {
				return at == addrPort(own.LocalAddr()) || c.known && at == addrPort(raw.LocalAddr())
			}}
			if err := s.Start(conn); err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			before := used()
			line := &deaf{PacketConn: raw}
			far := &quic.Transport{Conn: line}
			ctx, cancel := context.WithCancel(context.Background())
			var dialing sync.WaitGroup
			for i := range 2000 {
				dialing.Go(func() { _, _ = far.Dial(ctx, conn.LocalAddr(), client(), config()) })
				if i%20 == 0 {
					time.Sleep(5 * time.Millisecond)
				}
			}
			time.Sleep(1100 * time.Millisecond) // o ritmo por segundo recomeca
			s.door.mu.Lock()
			half := len(s.door.half)
			s.door.mu.Unlock()
			if most := map[bool]int{true: maxHalfPer, false: 0}[c.listening || c.known]; half > most {
				t.Errorf("%d ligacoes a meio", half)
			}
			line.mute.Store(true)
			cancel()
			dialing.Wait()
			_ = far.Close()
			raw.Close()
			after := used()
			t.Logf("%d a meio; de %d MB a %d MB", half, before, after)
			// O cliente corre no mesmo processo: ha uma folga para ele e para as reservas do QUIC.
			if after > before+20 {
				t.Errorf("a memoria passou de %d MB a %d MB", before, after)
			}
			if _, err := friend.dial(context.Background(), addrPort(conn.LocalAddr())); err != nil {
				t.Fatal("quem se espera ficou de fora:", err)
			}
			select {
			case <-came:
			case <-time.After(5 * time.Second):
				t.Fatal("a ligacao de quem se espera nao foi entregue")
			}
			for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
				s.door.mu.Lock()
				left := len(s.door.half)
				s.door.mu.Unlock()
				if left == 0 {
					break
				}
				if time.Now().After(end) {
					t.Fatal("os lugares nao vagaram")
				}
			}
		})
	}
}
