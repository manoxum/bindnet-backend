package access

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
)

// arrived faz de agente: diz se o outro computador o esta a usar.
type arrived struct {
	node.Direct
	yes   bool
	asked int
}

func (a *arrived) Arrived(context.Context, model.Pairing) bool { a.asked++; return a.yes }

func asking(ip string, headers ...string) *http.Request {
	r := httptest.NewRequest("GET", "/api/mesh/pairing/authorize", nil)
	r.Header.Set(headerOriginalIP, ip)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	return r
}

func ownAddress(t *testing.T) {
	netaddr.IsHostOwn = func(ip net.IP) bool { return ip.String() == "10.91.0.1" }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
}

// So o agente diz que um pedido veio pela internet direta; nenhum cabecalho o
// consegue dizer, nem abre a rede local ou o gateway a quem so aceita a direta.
func TestOnlyTheAgentVouchesForDirectInternet(t *testing.T) {
	ownAddress(t)
	only, computer := []string{media.P2P}, model.Pairing{ID: "computador"}
	forged := []string{"X-Bindnet-Medium", media.P2P, "X-Bindnet-Channel", media.P2P, "X-Forwarded-For", "10.91.0.1"}
	for _, c := range []struct {
		name, ip string
		headers  []string
		using    bool // o outro no esta mesmo a usar a internet direta
		want     string
	}{
		{"rede local", "192.0.2.7", nil, true, media.Network},
		{"rede local, entrada inventada", "192.0.2.7", []string{headerEntrance, media.P2P}, true, media.Network},
		{"rede local, outros inventados", "192.0.2.7", forged, true, media.Network},
		{"endereco publico", "203.0.113.9", nil, true, media.Network},
		{"gateway", "10.91.0.1", []string{headerEntrance, media.Gateway}, true, media.Gateway},
		{"gateway, site antigo", "10.91.0.1", []string{headerViaGateway, "1"}, true, media.Gateway},
		{"endereco local sem o agente o confirmar", "10.91.0.1", []string{headerEntrance, "direct"}, false, media.Gateway},
		{"o mesmo, com cabecalhos inventados", "10.91.0.1", append([]string{headerEntrance, media.P2P}, forged...), false, media.Gateway},
		{"internet direta", "10.91.0.1", []string{headerEntrance, "direct"}, true, media.P2P},
		{"sem endereco", "", nil, true, media.Gateway},
		{"endereco estragado", "192.0.2", nil, true, media.Gateway},
	} {
		gate := &Gate{Node: &node.Node{}}
		gate.SetDirect(&arrived{yes: c.using})
		got := gate.Medium(context.Background(), asking(c.ip, c.headers...), computer)
		if got != c.want || allows(only, got) != (c.want == media.P2P) {
			t.Errorf("%s: %q, esperado %q", c.name, got, c.want)
		}
		if got == media.P2P && allows([]string{media.Network, media.Gateway}, got) {
			t.Errorf("%s: passou sem a internet direta aceite", c.name)
		}
	}
}

// Sem agente ligado ao backend nunca ha internet direta; um celular continua a
// ser servido pelos canais que o agente ja escolheu.
func TestWithoutAnAgentNothingIsDirect(t *testing.T) {
	ownAddress(t)
	gate, r := &Gate{Node: &node.Node{}}, asking("10.91.0.1", headerEntrance, "direct")
	if got := gate.Medium(context.Background(), r, model.Pairing{ID: "computador"}); got != media.Gateway {
		t.Fatal(got)
	}
	if got := gate.Medium(context.Background(), r, model.Pairing{ID: "celular", Mobile: true}); got != "" || !allows([]string{media.USB}, got) {
		t.Fatal(got)
	}
}

// O sim vale um instante; o nao nunca se guarda, porque a ligacao pode abrir logo a seguir.
func TestTheAgentIsAskedOncePerInstant(t *testing.T) {
	ownAddress(t)
	agent, gate := &arrived{}, &Gate{Node: &node.Node{}}
	gate.SetDirect(agent)
	ask := func(id string) string {
		return gate.Medium(context.Background(), asking("10.91.0.1"), model.Pairing{ID: id})
	}
	if ask("a") != media.Gateway || ask("a") != media.Gateway || agent.asked != 2 {
		t.Fatal("guardou um nao", agent.asked)
	}
	agent.yes = true
	if ask("a") != media.P2P || ask("a") != media.P2P || agent.asked != 3 {
		t.Fatal("perguntou de mais", agent.asked)
	}
	if agent.yes = false; ask("b") != media.Gateway {
		t.Fatal("o sim de um no serviu a outro")
	}
}

// A API entre nos: o nginx diz a entrada, e o ultimo endereco e o que ele viu.
func TestPeerMedium(t *testing.T) {
	ownAddress(t)
	gate, p := &Gate{Node: &node.Node{}}, model.Pairing{ID: "computador"}
	gate.SetDirect(&arrived{yes: true})
	for _, c := range [][3]string{
		{"direct", "192.0.2.7", media.Network},
		{"direct", "10.91.0.1, 192.0.2.7", media.Network},
		{"direct", "192.0.2.7, 10.91.0.1", media.P2P},
		{"gateway", "10.91.0.1", media.Gateway},
		{"", "192.0.2.7", media.Gateway},
		{"p2p", "10.91.0.1", media.Gateway},
	} {
		if got := gate.PeerMedium(context.Background(), asking("", "X-Bindnet-Channel", c[0], "X-Forwarded-For", c[1]), p); got != c[2] {
			t.Errorf("%v: %q", c, got)
		}
	}
}
