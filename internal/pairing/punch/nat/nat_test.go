// Package nat corre o encontro de punch com sockets verdadeiros atras do NAT do Linux (ver
// run.sh). Sem ROLE nao faz nada.
package nat

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/punch/punchtest"
)

var servers = []netip.AddrPort{netip.MustParseAddrPort("192.0.2.53:3478"), netip.MustParseAddrPort("192.0.2.54:3478")}

func TestRole(t *testing.T) {
	switch os.Getenv("ROLE") {
	case "":
		t.Skip("corre em run.sh")
	case "stun":
		for _, at := range servers {
			go stun(t, at)
		}
		time.Sleep(3 * time.Minute)
	default:
		side(t, os.Getenv("ROLE"), os.Getenv("DIR"))
	}
}

func stun(t *testing.T, at netip.AddrPort) {
	conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(at))
	if err != nil {
		t.Error(err)
		return
	}
	for in := make([]byte, 100); ; {
		if size, from, err := conn.ReadFromUDPAddrPort(in); err == nil && size == 20 {
			_, _ = conn.WriteToUDPAddrPort(punchtest.Mapped(in[:size], from), from)
		}
	}
}

// side mostra o endereco ao outro por um ficheiro (e o que as pessoas fazem) e procura-o.
func side(t *testing.T, me, dir string) {
	came := make(chan *punch.Conn, 4)
	socket := &punch.Socket{Listening: func() bool { return true }, Known: func(netip.AddrPort) bool { return false }, Accepted: func(c *punch.Conn) { came <- c }}
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := socket.Start(conn); err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	patience, _ := time.ParseDuration(os.Getenv("PATIENCE") + "s")
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	own, err := socket.Address(ctx, servers[0])
	if err != nil {
		t.Fatal(err)
	}
	changes, _ := socket.Mapping(ctx, servers)
	t.Logf("%s e %s por fora; simetrico: %v", me, own, changes)
	if err := os.WriteFile(filepath.Join(dir, me+".tmp"), []byte(own.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Rename(filepath.Join(dir, me+".tmp"), filepath.Join(dir, me))
	other := filepath.Join(dir, map[string]string{"a": "b", "b": "a"}[me])
	var text []byte
	for text, err = os.ReadFile(other); err != nil && ctx.Err() == nil; text, err = os.ReadFile(other) {
		time.Sleep(50 * time.Millisecond)
	}
	late, _ := time.ParseDuration(os.Getenv("LATE") + "s")
	time.Sleep(late)
	if os.Getenv("SEEK") == "1" {
		go func() {
			if c, err := socket.Seek(ctx, netip.MustParseAddrPort(string(text)), func() time.Duration { return 500 * time.Millisecond }); err == nil {
				came <- c
			}
		}()
	}
	started := time.Now()
	select {
	case c := <-came:
		t.Logf("%s ligado em %s", me, time.Since(started))
		talk(t, c, me == "a")
	case <-ctx.Done():
		t.Fatal("nao se encontraram")
	}
}

// talk mede as voltas por um fio aberto por a.
func talk(t *testing.T, c *punch.Conn, first bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	open := c.Accept
	if first {
		open = c.Open
	}
	stream, err := open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !first {
		_, _ = io.Copy(stream, stream)
		return
	}
	all, one := []time.Duration{}, make([]byte, 1)
	for range 500 {
		start := time.Now()
		if _, err := stream.Write(one); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(stream, one); err != nil {
			t.Fatal(err)
		}
		all = append(all, time.Since(start))
	}
	slices.Sort(all)
	t.Logf("volta: mediana %s, p95 %s", all[250], all[475])
	_ = stream.Close()
}
