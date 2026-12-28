package nat

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/meet"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/punch/punchtest"
)

func took(t *testing.T, s *side, p model.Pairing) string {
	all := []time.Duration{}
	for range 200 {
		start := time.Now()
		if ask(t, s, p, "app.b.bnet.com") != http.StatusOK {
			t.Fatal("o servico falhou")
		}
		all = append(all, time.Since(start))
	}
	slices.Sort(all)
	return "pela ligacao direta: mediana " + all[100].String() + ", p95 " + all[190].String()
}

// Com um dos lados aberto a internet chega uma colagem; e quem fecha a internet direta a
// este no fica sem ela.
func TestOnePasteIsEnoughWhenTheOtherSideIsOpen(t *testing.T) {
	a, b, _ := far(t, punchtest.Symmetric, punchtest.Open)
	id := reaches(t, a, paste(t, a, b, "flowcore.a.bnet.com"), meet.Asked).PairingID
	pairOver(t, a, b, id)
	rules := media.Rules{Services: []string{media.Network}, Control: []string{media.Network}, Display: []string{media.Network}}
	if err := media.Save(context.Background(), b.Node.DB, id, rules); err != nil {
		t.Fatal(err)
	}
	until(t, "b continuou com a internet direta depois de a recusar", func() bool { return !b.Meet.Up(id) })
}

// stranger liga-se a s como faria qualquer pessoa na internet.
func stranger(t *testing.T, s *side, world *punchtest.Internet) *punch.Conn {
	t.Helper()
	address, err := s.Meet.Address(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	socket := &punch.Socket{Listening: func() bool { return false }, Known: func(netip.AddrPort) bool { return false }, Accepted: func(*punch.Conn) {}}
	if err := socket.Start(world.Listen("192.0.2.200", punchtest.Open)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(socket.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := socket.Seek(ctx, netip.MustParseAddrPort(address), func() time.Duration { return 50 * time.Millisecond })
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// Quem chega de fora dizendo ser um no ja emparelhado nao ganha o lugar dele, nem ve nada
// alem dos passos de um emparelhamento (o /status por provar so diz o estado).
func TestAStrangerOnTheInternetGetsNothing(t *testing.T) {
	a, b, _ := far(t, punchtest.Open, punchtest.Open)
	id := reaches(t, a, paste(t, a, b, "flowcore.a.bnet.com"), meet.Asked).PairingID
	pairOver(t, a, b, id)
	conn := stranger(t, a, worlds[a])
	hello, err := conn.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(hello, `{"fingerprint":"`+back+`","nodeName":"b","wants":true}`)
	if said, err := io.ReadAll(io.LimitReader(hello, 4096)); err != nil || !strings.Contains(string(said), front) {
		t.Fatal(string(said), err)
	}
	for _, path := range []string{"GET /_bindnet/pairing/authorize", "GET /", "GET /api/mesh/pairings", "GET /_bindnet/pairing/../../api/settings",
		"POST /_bindnet/pairing/" + id + "/changed", "GET /_bindnet/pairing/" + id + "/sealed", "GET /_bindnet/pairing/" + id + "/reverse",
		"GET /_bindnet/pairing/" + id + "/agent", "POST /_bindnet/pairing/" + id + "/revoke"} {
		method, target, _ := strings.Cut(path, " ")
		stream, err := conn.Open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(stream, method+" "+target+" HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: bindnet-sealed\r\nContent-Length: 0\r\n\r\n")
		_ = stream.SetReadDeadline(time.Now().Add(5 * time.Second))
		line := make([]byte, 12)
		if _, err := io.ReadFull(stream, line); err != nil || line[9] != '4' {
			t.Errorf("%s: %q %v", path, line, err)
		}
		stream.Close()
	}
	if got := state(t, a, id).State; got != model.StateActive || !a.Meet.Up(id) {
		t.Fatal("o estranho mexeu no emparelhamento", got)
	}
	linked(t, a, b, id)
}

// Desligada a internet direta, nada abre: nem o endereco se mostra, nem se procura ninguem.
func TestWithoutDirectInternetNothingOpens(t *testing.T) {
	a, _, _ := far(t, punchtest.Open, punchtest.Open)
	a.Meet.Server = func(context.Context) (string, error) { return "", nil }
	if address, err := a.Meet.Address(context.Background()); address != "" || err != nil {
		t.Fatal(address, err)
	}
	if _, err := a.Meet.Start(context.Background(), "198.51.100.9:40001", terms("flowcore.a.bnet.com")); err != meet.ErrOff {
		t.Fatal(err)
	}
}
