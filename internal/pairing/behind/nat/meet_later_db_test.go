package nat

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/meet"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/punch/punchtest"
	"bindnet/backend/internal/pairing/reverse"
)

// Revogado com o outro desligado: sem gateway, este continua a procura-lo ate o avisar.
func TestARevokedPeerIsToldWhenItComesBack(t *testing.T) {
	a, b, restart := far(t, punchtest.Open, punchtest.Open)
	id := reaches(t, a, paste(t, a, b, "flowcore.a.bnet.com"), meet.Asked).PairingID
	pairOver(t, a, b, id)
	stopOf(b)()
	until(t, "a nao deu pela falta de b", func() bool { return !a.Meet.Up(id) })
	if p, err := a.Actions.End(context.Background(), id); err != nil || p.LastError == "" {
		t.Fatal("o aviso devia ficar pendente", p.LastError, err)
	}
	time.Sleep(1500 * time.Millisecond) // a volta que antes esquecia o endereco
	restart(b)
	until(t, "b nao soube que foi revogado", func() bool {
		a.Reconciler.SyncOnce(context.Background())
		return state(t, b, id).State == model.StateRevokedRemote
	})
	until(t, "o aviso continuou pendente", func() bool { return state(t, a, id).LastError == "" })
}

// Uma ligacao direta que deixou de abrir so pesa no primeiro pedido.
func TestADeadDirectLinkIsTriedLast(t *testing.T) {
	a, b := apart(t, false)
	entrance(t, a)
	id := agree(t, b, a, "https://example.com", "app.b.bnet.com", "flowcore.a.bnet.com")
	pa := state(t, a, id)
	until(t, "sem caminho ate b", func() bool { return a.Node.Ways.Reverse.Has(id, media.Gateway) })
	tries := 0
	a.Node.Ways.Reverse.Bind(id, media.P2P, &reverse.Wire{End: func() {}, Open: func(context.Context) (io.ReadWriteCloser, error) {
		tries++
		time.Sleep(300 * time.Millisecond)
		return nil, errors.New("morta")
	}})
	for range 5 {
		start := time.Now()
		if status := ask(t, a, pa, "app.b.bnet.com"); status != http.StatusOK {
			t.Fatal(status)
		}
		t.Log(time.Since(start))
	}
	if tries != 1 {
		t.Fatal("cada pedido voltou a esperar pela ligacao morta:", tries)
	}
}

// Quem so aceita o controlo pelo gateway nao o recebe por aqui, nem os servicos o abrem.
func TestSessionsThatRefuseDirectInternetAreNotPresented(t *testing.T) {
	a, b, _ := far(t, punchtest.Open, punchtest.Open)
	id := reaches(t, a, paste(t, a, b, "flowcore.a.bnet.com"), meet.Asked).PairingID
	pairOver(t, a, b, id)
	pa := state(t, a, id)
	presented := map[string]int{}
	for _, suffix := range []string{"/agent", "/services"} {
		b.routes.HandleFunc("GET /api/mesh/pairing/{id}"+suffix, func(w http.ResponseWriter, _ *http.Request) {
			presented[suffix]++
			w.WriteHeader(http.StatusTeapot)
		})
	}
	try := func(suffix string) int {
		_, err := a.Meet.Dial(context.Background(), pa, suffix, "x")
		if err == nil {
			t.Fatal("abriu")
		}
		return presented[suffix]
	}
	if try("/agent") != 1 || try("/services") != 1 {
		t.Fatal("aceites nas duas sessoes, deviam chegar", presented)
	}
	rules := media.Rules{Services: []string{media.P2P}, Control: []string{media.Gateway}, Display: []string{media.P2P}}
	if err := media.Save(context.Background(), b.Node.DB, id, rules); err != nil {
		t.Fatal(err)
	}
	if try("/agent") != 1 || try("/services") != 2 {
		t.Fatal("o controlo so pelo gateway passou pela internet direta", presented)
	}
}
