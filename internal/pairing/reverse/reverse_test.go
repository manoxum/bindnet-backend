package reverse

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/model"
)

const (
	id = "11111111-2222-4333-8444-555555555555"
	by = "network"
)

// Os primeiros bytes de quem liga e de quem atende chegam inteiros, sem nada do que se
// disse enquanto a ligacao esperava.
func TestAParkedConnectionBecomesAStream(t *testing.T) {
	var hub Hub
	if _, err := hub.Dial(t.Context(), id, by); !errors.Is(err, ErrNone) || hub.Has(id, by) {
		t.Fatal("ha caminho sem ninguem ter ligado", err)
	}
	near, far := net.Pipe()
	hub.Park(id, by, near)
	if hub.Has(id, "gateway") || !hub.Within(id, time.Minute) {
		t.Fatal("o que chega por um meio serviu a outro")
	}
	go func() {
		for range 3 {
			_, _ = far.Write([]byte{Alive})
		}
		if Wait(far, func() bool { return true }) == nil {
			_, _ = io.CopyN(far, far, 3)
		}
	}()
	stream, err := hub.Dial(t.Context(), id, by)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 3)
	go func() { _, _ = stream.Write([]byte{0, 1, 0}) }()
	if _, err := io.ReadFull(stream, got); err != nil || string(got) != "\x00\x01\x00" {
		t.Fatal(got, err)
	}
}

// Com a ultima gasta, um pedido espera pela seguinte em vez de falhar.
func TestARequestWaitsForTheNextOne(t *testing.T) {
	var hub Hub
	hub.seen = map[lane]time.Time{{id, by}: time.Now()}
	near, far := net.Pipe()
	go func() {
		time.Sleep(50 * time.Millisecond)
		hub.Park(id, by, near)
		_ = Wait(far, func() bool { return true })
	}()
	if _, err := hub.Dial(t.Context(), id, by); err != nil {
		t.Fatal(err)
	}
}

func TestADeadPeerIsNoticed(t *testing.T) {
	before := answer
	answer = 50 * time.Millisecond
	defer func() { answer = before }()
	var hub Hub
	var ends []net.Conn
	for range maxParked {
		near, far := net.Pipe()
		go func() { _, _ = io.Copy(io.Discard, far) }()
		ends = append(ends, far)
		if _, ok := hub.Park(id, by, near); !ok {
			t.Fatal("recusou uma ligacao que cabia")
		}
	}
	if _, ok := hub.Park(id, by, ends[0]); ok {
		t.Fatal("guardou ligacoes sem limite")
	}
	stream, err := hub.Dial(t.Context(), id, by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Read(make([]byte, 1)); err == nil {
		t.Fatal("leu de quem ja la nao esta")
	}
	if hub.Has(id, by) {
		t.Fatal("as outras ligacoes da mesma rede ficaram")
	}
}

func TestSpeakingTooEarlyCloses(t *testing.T) {
	for _, first := range []byte{Ready, 7, 'H'} {
		var hub Hub
		near, far := net.Pipe()
		parked, _ := hub.Park(id, by, near)
		_, _ = far.Write([]byte{first})
		if _, err := parked.Read(make([]byte, 1)); err == nil {
			t.Fatal("aceitou", first)
		}
	}
}

func TestAnnouncementsHaveLittleRoom(t *testing.T) {
	var hub Hub
	real := Hello{Fingerprint: "aaaaaaaaaaaaaaaa"}
	say := func(hello Hello, source string) bool {
		near, _ := net.Pipe()
		_, ok := hub.Announce(hello, source, near)
		return ok
	}
	if !say(real, "192.168.12.9") || say(real, "192.168.12.66") || !say(real, "192.168.12.9") {
		t.Fatal("outro endereco tirou o lugar a quem la estava, ou o proprio nao pode voltar")
	}
	if !say(Hello{Fingerprint: "bbbbbbbbbbbbbbbb"}, "192.168.12.9") || say(Hello{Fingerprint: "cccccccccccccccc"}, "192.168.12.9") {
		t.Fatal("um endereco so pode mostrar dois")
	}
	name := Channel(real.Fingerprint)
	for _, test := range []struct {
		channel string
		want    string
	}{{"192.168.12.9:8531", name}, {name, name}, {"192.168.12.66:8531", ""}} {
		if got := hub.For(model.Pairing{PeerFingerprint: real.Fingerprint, Channels: []string{test.channel}}); got != test.want {
			t.Errorf("%s: %q", test.channel, got)
		}
	}
	hub.At(name).End(&hub)
	if hub.At(name) != nil {
		t.Fatal("o anuncio continuou depois de acabar")
	}
}

// Um pedido por um anuncio cuja ligacao caiu falha, e o no sai da busca.
func TestALostAnnouncementGoesAway(t *testing.T) {
	var hub Hub
	near, far := net.Pipe()
	link, _ := hub.Announce(Hello{Fingerprint: "aaaaaaaaaaaaaaaa"}, "192.168.12.9", near)
	far.Close()
	request, _ := http.NewRequestWithContext(context.Background(), "GET", "http://x/", nil)
	if _, err := link.RoundTrip(request); err == nil || len(hub.Links()) != 0 {
		t.Fatal(err, len(hub.Links()))
	}
}
