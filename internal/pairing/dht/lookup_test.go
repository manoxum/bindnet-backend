package dht_test

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"testing"

	"bindnet/backend/internal/pairing/dht"
	"bindnet/backend/internal/pairing/dht/dhttest"
)

func TestOneAnnouncesAndTheOtherFindsIt(t *testing.T) {
	world, key := dhttest.New(), dht.Hash{1, 2, 3}
	a := dht.New(world.Listen(netip.MustParseAddrPort("203.0.113.7:1111")))
	b := dht.New(world.Listen(netip.MustParseAddrPort("198.51.100.9:2222")))
	defer a.Close()
	defer b.Close()
	if _, err := a.Lookup(context.Background(), world.Bootstrap(), key, 40001); err != nil {
		t.Fatal(err)
	}
	result, err := b.Lookup(context.Background(), world.Bootstrap(), key, 0)
	want := netip.MustParseAddrPort("203.0.113.7:40001") // a porta dita, nao a do socket da DHT
	if err != nil || !slices.Equal(result.Peers, []netip.AddrPort{want}) || result.Answered == 0 {
		t.Fatal(result, err)
	}
}

// Os mais proximos da chave aceitam o anuncio e nao o guardam: ha de ficar noutros.
func TestAnnouncesPastNodesThatForget(t *testing.T) {
	world, key := dhttest.New(), dht.Hash{1, 2, 3}
	world.Forget(key, 12)
	a := dht.New(world.Listen(netip.MustParseAddrPort("203.0.113.7:1111")))
	b := dht.New(world.Listen(netip.MustParseAddrPort("198.51.100.9:2222")))
	defer a.Close()
	defer b.Close()
	if _, err := a.Lookup(context.Background(), world.Bootstrap(), key, 40001); err != nil {
		t.Fatal(err)
	}
	at := netip.MustParseAddrPort("203.0.113.7:40001")
	if r, err := b.Lookup(context.Background(), world.Bootstrap(), key, 0); err != nil || r.Votes[at] < 2 {
		t.Fatal(r, err)
	}
}

func TestBadAddressesFromStrangersAreDropped(t *testing.T) {
	world, key := dhttest.New(), dht.Hash{9}
	for _, bad := range []string{"127.0.0.1:5000", "192.168.1.1:5000", "10.0.0.1:5000", "100.64.0.1:5000", "224.0.0.1:5000", "0.1.2.3:5000", "203.0.113.5:53"} {
		world.Publish(key, netip.MustParseAddrPort(bad))
	}
	c := dht.New(world.Listen(netip.MustParseAddrPort("203.0.113.7:1111")))
	defer c.Close()
	if r, err := c.Lookup(context.Background(), world.Bootstrap(), key, 0); err != nil || len(r.Peers) != 0 {
		t.Fatal(r, err)
	}
	for i := range 90 {
		world.Publish(key, netip.AddrPortFrom(netip.MustParseAddr("198.51.100.1"), uint16(2000+i)))
	}
	if r, _ := c.Lookup(context.Background(), world.Bootstrap(), key, 0); len(r.Peers) != 32 {
		t.Fatal(len(r.Peers))
	}
}

func TestNoNetworkIsSaid(t *testing.T) {
	c := dht.New(dhttest.New().Listen(netip.MustParseAddrPort("203.0.113.7:1111")))
	defer c.Close()
	if _, err := c.Lookup(context.Background(), []netip.AddrPort{netip.MustParseAddrPort("192.0.2.200:6881")}, dht.Hash{}, 0); !errors.Is(err, dht.ErrNoNetwork) {
		t.Fatal(err)
	}
}

func FuzzDecode(f *testing.F) {
	for _, seed := range []string{"d1:t2:aa1:y1:re", "lllllllli1eeeeeeeee", "i99999999999999999999e", "d1:ae", "5:ab", "-1:"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if value, err := dht.Decode(data); err == nil {
			dht.Encode(value)
		}
	})
}
