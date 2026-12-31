package byid_test

import (
	"context"
	"crypto/sha1"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/dht/dhttest"
	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/punch/punchtest"
	"bindnet/backend/internal/pairing/reverse"
)

var stunServer = netip.MustParseAddrPort("192.0.2.53:3478")

type world struct {
	net *punchtest.Internet
	dht *dhttest.Network
}

func newWorld() world { return world{punchtest.New(stunServer.String()), dhttest.New()} }

type node struct {
	*byid.Finder
	met  chan byid.Met
	last chan *punch.Conn
}

func socket(t *testing.T, s *punch.Socket, w world, ip string) netip.AddrPort {
	t.Helper()
	if err := s.Start(w.net.Listen(ip, punchtest.Restricted)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	own, err := s.Address(context.Background(), stunServer)
	if err != nil {
		t.Fatal(err)
	}
	return own
}

func (w world) node(t *testing.T, fingerprint, ip string) *node {
	n := &node{met: make(chan byid.Met, 4), last: make(chan *punch.Conn, 4)}
	s := &punch.Socket{Listening: func() bool { return false }, Known: func(netip.AddrPort) bool { return false }}
	n.Finder = &byid.Finder{
		Me: func(context.Context) (reverse.Hello, error) {
			return reverse.Hello{Fingerprint: fingerprint, NodeName: "no-" + fingerprint[:4], Version: "1.0.0"}, nil
		},
		Met:       func(m byid.Met) { n.last <- m.Conn; n.met <- m },
		Listen:    w.listen(ip),
		Bootstrap: func(context.Context) []netip.AddrPort { return w.dht.Bootstrap() },
		WatchEach: 100 * time.Millisecond, SearchEach: 100 * time.Millisecond, Settle: 300 * time.Millisecond, Span: 20 * time.Second,
	}
	s.Accepted = func(c *punch.Conn) {
		if !n.Accept(c) {
			c.Close()
		}
	}
	own := socket(t, s, w, ip)
	n.Punch = func(context.Context) (byid.Seeker, netip.AddrPort, error) { return s, own, nil }
	t.Cleanup(func() { n.Sync(context.Background(), false) })
	return n
}

// impostor publica-se como presenca de id e atende quem o bater, gravando o que lhe disserem.
func (w world) impostor(t *testing.T, fingerprint, ip, id string) <-chan string {
	heard := make(chan string, 16)
	s := &punch.Socket{Listening: func() bool { return true }, Known: func(netip.AddrPort) bool { return false }}
	s.Accepted = func(c *punch.Conn) {
		go func() {
			stream, err := c.Accept(context.Background())
			if err != nil {
				return
			}
			buffer := make([]byte, 1024)
			n, _ := stream.Read(buffer)
			_, _ = io.WriteString(stream, `{"hello":{"fingerprint":"`+fingerprint+`","nodeName":"eve"}}`+"\n")
			rest, _ := io.ReadAll(stream)
			heard <- string(buffer[:n]) + string(rest)
		}()
	}
	own := socket(t, s, w, ip)
	w.dht.Publish(sha1.Sum([]byte("bindnet-dht-v1:"+strings.ReplaceAll(id, " ", ""))), own)
	// O NAT restrito so deixa entrar de quem ja se procurou: procura o no honesto.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	go func() {
		// Conforme os numeros das batidas liga um ou o outro lado.
		if c, err := s.Seek(ctx, netip.MustParseAddrPort("198.51.100.9:40001"), func() time.Duration { return 100 * time.Millisecond }); err == nil {
			s.Accepted(c)
		}
	}()
	return heard
}

func (w world) listen(ip string) func() (net.PacketConn, error) {
	return func() (net.PacketConn, error) { return w.dht.Listen(netip.MustParseAddrPort(ip + ":1111")), nil }
}

func speaks(t *testing.T, from *punch.Conn, accepted <-chan *punch.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	to := <-accepted
	out, err := from.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.WriteString(out, "ola"); out.Close() }()
	in, err := to.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(in); err != nil || string(got) != "ola" {
		t.Fatal(string(got), err)
	}
}
