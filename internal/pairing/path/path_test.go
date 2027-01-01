package path

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMeshAfterTryingTheRest(t *testing.T) {
	l := New()
	l.from = time.Now().Add(-26 * time.Second)
	l.Begin(LAN)
	l.End(LAN, Absent)
	l.Begin(Public)
	l.End(Public, Absent)
	l.End(Public, Found)
	l.End(Public, Absent) // uma leitura seguinte vazia nao desdiz a anterior
	l.Begin(Mesh)
	l.Begin(P2P)
	l.End(Mesh, Found)
	sent := l.As(Mesh) // o que segue no pedido, antes de se saber se chega
	l.Use(Mesh)
	l.End(P2P, Silent) // ja depois: nao conta
	for _, way := range []*Way{sent, l.Way()} {
		got := map[string]string{}
		for _, one := range way.Tries {
			got[one.Kind] = one.Result
		}
		if way.Used != Mesh || way.MS < 26_000 || got[LAN] != Absent || got[Public] != Found || got[Mesh] != Used || got[P2P] != Pending {
			t.Fatalf("resumo: %+v", way)
		}
	}
	view := l.Way().View()
	if view.Text != "Malha, através de outro Bindnet, em 26 s" || len(view.Others) != 3 || !strings.HasPrefix(view.Others[2], "Internet direta: ainda sem resposta") {
		t.Fatalf("texto: %q %q", view.Text, view.Others)
	}
}

func TestFailedSearchStillTellsWhatWasTried(t *testing.T) {
	l := New()
	l.Begin(P2P)
	if view := l.Way().View(); view.Text != "" || !strings.Contains(view.Others[0], "a tentar") {
		t.Fatalf("a meio: %+v", view)
	}
	l.End(P2P, OtherPort)
	if view := l.Way().View(); view.Used != "" || !strings.Contains(view.Others[0], "outra porta") {
		t.Fatalf("no fim: %+v", view)
	}
}

// O que o outro diz nao e prova: vale o caminho por onde o pedido chegou, e so se aceitam as
// palavras conhecidas.
func TestReceivedTrustsOnlyItsOwnEyes(t *testing.T) {
	said := &Way{Used: LAN, MS: -5, Tries: []Try{{LAN, Used, 10}, {P2P, Silent, 1 << 60}, {P2P, Found, 1}, {"<b>", Silent, 1}, {Gateway, "203.0.113.7", 1}}}
	way := Received(said, Mesh)
	if way.Used != Mesh || way.MS != 0 || !slices.Equal(way.Tries, []Try{{P2P, Silent, longest}}) {
		t.Fatalf("recebido: %+v", way)
	}
	if old := Received(nil, LAN).View(); old.Text != "Rede local" || old.Others != nil {
		t.Fatalf("de um no antigo: %+v", old)
	}
}

// Nada do que segue pode levar um endereco.
func TestNothingCarriesAnAddress(t *testing.T) {
	l := New()
	l.Use(Of("203.0.113.7:8531"))
	raw, _ := json.Marshal(l.Way().View())
	if strings.Contains(string(raw), "203.0") {
		t.Fatalf("leva o endereço: %s", raw)
	}
}

func TestKinds(t *testing.T) {
	for channel, want := range map[string]string{"https://a.exemplo.st": Gateway, "192.168.1.2:8531": LAN, "100.70.1.2:8531": VPN, "203.0.113.7:8531": Internet, "pc.local:8531": LAN} {
		if got := Of(channel); got != want {
			t.Errorf("%s: %s", channel, got)
		}
	}
	if Source("") != Gateway || Source("::ffff:192.168.1.2") != LAN || Direct(netip.AddrPort{}) != Mesh || Direct(netip.MustParseAddrPort("203.0.113.7:1")) != P2P {
		t.Error("origem")
	}
}

func TestStarted(t *testing.T) {
	l := New()
	if Started(With(context.Background(), l)) != l || Started(context.Background()) == nil {
		t.Error("continua o que há ou começa outro")
	}
}

func TestNobodyWaiting(t *testing.T) {
	var l *Log
	l.Begin(P2P)
	l.End(P2P, Silent)
	l.Use(P2P)
	if l.Way().View() != nil || l.As(P2P) != nil || l.Chosen() != "" {
		t.Error("um registo vazio não diz nada")
	}
}
