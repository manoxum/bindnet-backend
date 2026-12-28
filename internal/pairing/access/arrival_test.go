package access

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"testing"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/ways"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// carried faz de agente: diz por que meio traz o celular.
type carried struct {
	node.Direct
	by string
}

func (c carried) PhoneMedium(context.Context, model.Pairing) string { return c.by }

const bridge = "172.31.0.1"

// O meio de um celular trazido pelo agente e o que o agente diz, e so ele: nem um
// cabecalho o muda, nem um endereco da rede o deixa passar por outro.
func TestTheAgentTellsHowAPhoneArrives(t *testing.T) {
	ownAddress(t)
	media.LearnBridges([]string{bridge})
	defer media.LearnBridges(nil)
	phone := model.Pairing{ID: "celular", Mobile: true}
	for _, c := range []struct{ name, channel, source, by, peer, service string }{
		{"internet direta", "direct", "10.91.0.1", media.P2P, media.P2P, ""},
		{"internet direta, visto pela ponte", "direct", bridge, media.P2P, media.P2P, media.P2P},
		{"gateway pelo agente", "direct", "10.91.0.1", media.Gateway, media.Gateway, ""},
		{"gateway pelo nginx", "gateway", "10.91.0.1", media.P2P, media.Gateway, media.Gateway},
		{"o agente nao diz", "direct", "10.91.0.1", "", "", ""},
		{"o agente nao diz, visto pela ponte", "direct", bridge, "", "", media.Network},
		{"rede local, com outra ligacao pela internet direta", "direct", "192.0.2.7", media.P2P, media.Network, media.Network},
	} {
		gate := &Gate{Node: &node.Node{}}
		gate.SetDirect(carried{by: c.by})
		headers := []string{"X-Bindnet-Medium", media.USB, "X-Bindnet-Channel", c.channel, "X-Forwarded-For", "192.0.2.50, " + c.source}
		if c.channel == "gateway" {
			headers = append(headers, headerEntrance, media.Gateway)
		}
		r := asking(c.source, headers...)
		if got := gate.PeerMedium(context.Background(), r, phone); got != c.peer {
			t.Errorf("%s: API entre nos %q, esperado %q", c.name, got, c.peer)
		}
		if got := gate.Medium(context.Background(), r, phone); got != c.service {
			t.Errorf("%s: servicos %q, esperado %q", c.name, got, c.service)
		}
	}
}

// Um computador visto pela ponte so conta como internet direta se o agente o disser.
func TestAComputerBehindTheBridge(t *testing.T) {
	ownAddress(t)
	media.LearnBridges([]string{bridge})
	defer media.LearnBridges(nil)
	for yes, want := range map[bool]string{true: media.P2P, false: media.Gateway} {
		gate := &Gate{Node: &node.Node{}}
		gate.SetDirect(&arrived{yes: yes})
		if got := gate.Medium(context.Background(), asking(bridge), model.Pairing{ID: "computador"}); got != want {
			t.Error(yes, got)
		}
	}
}

// O que vem por dentro de um fio aberto pelo gateway conta como gateway, por muito
// que o agente e os cabecalhos digam que e a internet direta.
func TestWhatComesInsideTheGatewayIsTheGateway(t *testing.T) {
	ownAddress(t)
	nginx, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer nginx.Close()
	edge := ways.Edge
	ways.Edge = nginx.Addr().String()
	defer func() { ways.Edge = edge }()
	gate, p := &Gate{Node: &node.Node{}}, model.Pairing{ID: "computador"}
	gate.SetDirect(&arrived{yes: true})
	conn, err := gate.Tunnels.Join(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	address, port, _ := net.SplitHostPort(conn.LocalAddr().String())
	from := func(address string) *http.Request {
		return asking(address, headerEntrance, "direct", "X-Bindnet-Channel", "direct", "X-Forwarded-For", "192.0.2.9, "+address, headerOriginalPort, port)
	}
	// Outro aparelho pode sair pela mesma porta: esse nao veio pelo gateway.
	if other := from("192.0.2.7"); gate.Medium(context.Background(), other, p) != media.Network || gate.PeerMedium(context.Background(), other, p) != media.Network {
		t.Error("a porta sozinha fez passar um aparelho da rede pelo gateway")
	}
	r := from(address)
	service, peer := gate.Medium(context.Background(), r, p), gate.PeerMedium(context.Background(), r, p)
	gate.Tunnels.Drop(conn)
	after := gate.Medium(context.Background(), from("10.91.0.1"), p)
	if service != media.Gateway || peer != media.Gateway || after != media.P2P {
		t.Fatal(service, peer)
	}
}

// Por um fio que este no abriu a um par atras de um NAT vem-se da rede local, mas nunca
// como se fosse deste computador: com outro nome no TLS, o par passava sem token.
func TestWhatComesInsideATunnelIsNeverLocal(t *testing.T) {
	ownAddress(t)
	netaddr.IsHostOwn = func(net.IP) bool { return true }
	nginx, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer nginx.Close()
	edge := ways.Edge
	ways.Edge = nginx.Addr().String()
	defer func() { ways.Edge = edge }()
	db, err := sql.Open("pgx", "postgres://ninguem@127.0.0.1:1/nada") // so para nao ser nil
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	gate, p := &Gate{Node: &node.Node{DB: db}}, model.Pairing{ID: "computador"}
	conn, err := gate.Tunnels.JoinBy(context.Background(), p.ID, media.Network)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Tunnels.Drop(conn)
	address, port, _ := net.SplitHostPort(conn.LocalAddr().String())
	r := asking(address, headerOriginalPort, port, headerOriginalHost, "app.b.bnet.com", headerTLSName, "app.b.bnet.com")
	if gate.Medium(context.Background(), r, p) != media.Network {
		t.Error("nao contou como rede local")
	}
	if gate.Authorize(context.Background(), r) {
		t.Error("um par passou sem token, como se fosse este computador")
	}
	r.Header.Set(headerOriginalPort, "1")
	if !gate.Authorize(context.Background(), r) {
		t.Error("o browser deste computador deixou de passar")
	}
}
