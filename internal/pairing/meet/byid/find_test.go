package byid_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/path"
)

const (
	ana  = "0123456789abcdef0123456789abcdef"
	rui  = "fedcba9876543210fedcba9876543210"
	eve  = "00112233445566778899aabbccddeeff"
	wait = 30 * time.Second
)

func quiet(string) {}

func TestFindsByIDAndOnlyThenSaysWhoItIs(t *testing.T) {
	w := newWorld()
	target, seeker := w.node(t, ana, "203.0.113.7"), w.node(t, rui, "198.51.100.9")
	target.Sync(context.Background(), true)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	log := path.New()
	met, err := seeker.Find(path.With(ctx, log), bindnetid.Of(ana), quiet)
	if err != nil || !met.Searching || met.Peer.Fingerprint != ana || met.Peer.NodeName != "no-"+ana[:4] {
		t.Fatal(met.Peer, err)
	}
	log.Use(path.P2P)
	if way := log.Way(); len(way.Tries) < 2 || way.Tries[0].Kind != path.Public || way.Tries[0].Result != path.Found || way.Tries[1].Result != path.Used {
		t.Fatalf("caminhos: %+v", way)
	}
	select {
	case got := <-target.met:
		if got.Searching || got.Peer.Fingerprint != rui || got.Peer.NodeName != "no-"+rui[:4] {
			t.Fatal(got.Peer)
		}
	case <-ctx.Done():
		t.Fatal("o alvo não soube")
	}
	// A ligacao fica para quem a usa: nenhum fio da apresentacao a espera.
	speaks(t, met.Conn, target.last)
}

// Procurando-se os dois, cada um fica com o outro: achou-o, ou foi procurado por ele (e o
// pedido que chega acaba a procura).
func TestBothSearchingEachOther(t *testing.T) {
	w := newWorld()
	a, b := w.node(t, ana, "203.0.113.7"), w.node(t, rui, "198.51.100.9")
	a.Sync(context.Background(), true)
	b.Sync(context.Background(), true)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	out := make(chan string, 2)
	reach := func(n *node, other string) {
		searching, stop := context.WithCancel(ctx)
		defer stop()
		found := make(chan byid.Met, 1)
		go func() {
			if met, err := n.Find(searching, bindnetid.Of(other), quiet); err == nil {
				found <- met
			}
		}()
		select {
		case met := <-found:
			out <- met.Peer.Fingerprint
		case met := <-n.met:
			out <- met.Peer.Fingerprint
		case <-ctx.Done():
			out <- "ninguém"
		}
	}
	go reach(a, rui)
	go reach(b, ana)
	first, second := <-out, <-out
	if !(first == ana && second == rui || first == rui && second == ana) {
		t.Fatal(first, second)
	}
}

// Quem esta desligado nao se encontra, e quem so publica um endereco nao recebe nada.
func TestOffIsNotFound(t *testing.T) {
	w := newWorld()
	target, seeker := w.node(t, ana, "203.0.113.7"), w.node(t, rui, "198.51.100.9")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := seeker.Find(ctx, bindnetid.Of(ana), quiet); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if len(target.met) != 0 {
		t.Fatal("o alvo desligado atendeu")
	}
}

// Um estranho que se faz passar (sem o fingerprint) nao recebe o nome de quem procura.
func TestAWrongIDGetsNothing(t *testing.T) {
	w := newWorld()
	seeker := w.node(t, rui, "198.51.100.9")
	heard := w.impostor(t, eve, "192.0.2.200", bindnetid.Of(ana))
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if _, err := seeker.Find(ctx, bindnetid.Of(ana), quiet); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	var said string
	select {
	case said = <-heard:
	case <-time.After(wait):
		t.Fatal("o impostor não foi procurado")
	}
	if said != `{"want":"`+bindnetid.Of(ana)+`"}`+"\n" {
		t.Fatalf("enviou %q", said)
	}
}

// Quem pede a procura sabe onde ela parou; enderecos inventados nao sao um anuncio.
func TestTheSearchSaysHowFarItGot(t *testing.T) {
	w := newWorld()
	w.dht.Lie()
	seeker := w.node(t, rui, "198.51.100.9")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	said := []string{}
	_, _ = seeker.Find(ctx, bindnetid.Of(ana), func(step string) { said = append(said, step) })
	if len(said) != 2 || !strings.Contains(said[0], "a publicar") || !strings.Contains(said[1], "ainda não se anunciou") {
		t.Fatal(said)
	}
}

// Os inventados tambem nao tapam o lugar do verdadeiro.
func TestFindsAmongInventedAddresses(t *testing.T) {
	w := newWorld()
	w.dht.Lie()
	target, seeker := w.node(t, ana, "203.0.113.7"), w.node(t, rui, "198.51.100.9")
	target.Sync(context.Background(), true)
	time.Sleep(2 * time.Second) // batendo aos inventados, os lugares esgotavam-se aqui
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if met, err := seeker.Find(ctx, bindnetid.Of(ana), quiet); err != nil || met.Peer.Fingerprint != ana {
		t.Fatal(met.Peer, err)
	}
}
