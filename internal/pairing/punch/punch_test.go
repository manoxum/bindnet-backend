package punch_test

import (
	"context"
	"io"
	"net/netip"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/punch/punchtest"
)

var servers = []netip.AddrPort{netip.MustParseAddrPort("192.0.2.53:3478"), netip.MustParseAddrPort("192.0.2.54:3478")}

type end struct {
	*punch.Socket
	came chan *punch.Conn
	at   netip.AddrPort
}

func start(t *testing.T, world *punchtest.Internet, public string, kind punchtest.Kind, shown bool) *end {
	e := &end{came: make(chan *punch.Conn, 4)}
	e.Socket = &punch.Socket{Listening: func() bool { return shown }, Known: func(netip.AddrPort) bool { return false }, Accepted: func(c *punch.Conn) { e.came <- c }}
	if err := e.Start(world.Listen(public, kind)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	var err error
	if e.at, err = e.Address(context.Background(), servers[0]); err != nil || e.at.Addr().String() != public {
		t.Fatal(e.at, err)
	}
	e.Mapping(context.Background(), servers)
	return e
}

func often() time.Duration { return 50 * time.Millisecond }

// meet procura dos lados que pedirem e da a primeira ligacao de cada um.
func meet(a, b *end, both bool, wait time.Duration) (*punch.Conn, *punch.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	seek := func(from, to *end) {
		if c, err := from.Seek(ctx, to.at, often); err == nil {
			from.came <- c
		}
	}
	go seek(a, b)
	if both {
		go seek(b, a)
	}
	take := func(e *end) *punch.Conn {
		select {
		case c := <-e.came:
			return c
		case <-ctx.Done():
			return nil
		}
	}
	return take(a), take(b)
}

func TestWhoCanMeetWhom(t *testing.T) {
	for name, c := range map[string]struct {
		a, b  punchtest.Kind
		both  bool
		shown bool
		meets bool
	}{
		"restritos, os dois colam":            {punchtest.Restricted, punchtest.Restricted, true, true, true},
		"restritos, so um cola":               {punchtest.Restricted, punchtest.Restricted, false, true, false},
		"o outro aberto, so um cola":          {punchtest.Restricted, punchtest.Open, false, true, true},
		"o outro aberto e sem mostrar":        {punchtest.Restricted, punchtest.Open, false, false, false},
		"um simetrico e o outro restrito":     {punchtest.Symmetric, punchtest.Restricted, true, true, true},
		"os dois simetricos":                  {punchtest.Symmetric, punchtest.Symmetric, true, true, false},
		"um simetrico e o outro aberto, cola": {punchtest.Symmetric, punchtest.Open, false, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := punchtest.New(servers[0].String(), servers[1].String())
			a, b := start(t, world, "203.0.113.7", c.a, c.shown), start(t, world, "198.51.100.9", c.b, c.shown)
			wait := 1500 * time.Millisecond
			if c.meets {
				wait = 10 * time.Second
			}
			ca, cb := meet(a, b, c.both, wait)
			if (ca != nil && cb != nil) != c.meets {
				t.Fatal(ca, cb)
			}
			if !c.meets {
				return
			}
			speaks(t, ca, cb)
			speaks(t, cb, ca)
		})
	}
}

func speaks(t *testing.T, from, to *punch.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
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

func TestASymmetricNATIsNoticed(t *testing.T) {
	world := punchtest.New(servers[0].String(), servers[1].String())
	for kind, want := range map[punchtest.Kind]bool{punchtest.Restricted: false, punchtest.Symmetric: true} {
		e := start(t, world, []string{"", "203.0.113.7", "198.51.100.9"}[kind], kind, true)
		if e.Changes(context.Background(), servers) != want || e.Changes(context.Background(), servers[:1]) {
			t.Error(kind)
		}
	}
}
