package access

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/signing"
)

// O browser deste computador passa sem token; o que chega pelo canal dos
// emparelhados nao, mesmo com o endereco deste computador e outro site no Host.
func TestTheChannelOfPairedNodesIsNeverLocal(t *testing.T) {
	netaddr.IsHostOwn = func(ip net.IP) bool { return ip.String() == "10.91.0.1" }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	ask := func(ip, tlsName string) (local, viaPaired bool) {
		r := httptest.NewRequest("GET", "/api/mesh/pairing/authorize", nil)
		r.Header.Set(headerOriginalHost, "loja.a.bnet.com")
		r.Header.Set(headerOriginalIP, ip)
		if tlsName != "" {
			r.Header.Set(headerTLSName, tlsName)
		}
		return fromThisComputer(r), openedForPairedNodes(r)
	}
	for _, c := range []struct {
		ip, tlsName      string
		local, viaPaired bool
	}{
		{"10.91.0.1", "", true, false}, // site antigo, sem o cabecalho, ou HTTP
		{"10.91.0.1", "loja.a.bnet.com", true, false},
		{"10.91.0.1", netaddr.DirectDomain, true, true},
		{"10.91.0.1", "Mesh-Direct.Bindnet.Internal.", true, true},
		{"192.168.1.7", "loja.a.bnet.com", false, false},
		{"lixo", netaddr.DirectDomain, false, true},
	} {
		if local, viaPaired := ask(c.ip, c.tlsName); local != c.local || viaPaired != c.viaPaired {
			t.Fatalf("%q por %q: local %v, canal dos emparelhados %v", c.ip, c.tlsName, local, viaPaired)
		}
	}
	// O resto (token, oferta) confere-se com a base: ver engine/mobile_test.go.
	r := httptest.NewRequest("GET", "/api/mesh/pairing/authorize", nil)
	r.Header.Set(headerOriginalHost, "loja.a.bnet.com")
	r.Header.Set(headerOriginalIP, "10.91.0.1")
	if !(&Gate{Node: &node.Node{}}).Authorize(context.Background(), r) {
		t.Fatal("o browser deste computador tem de passar")
	}
}

// Um token capturado nao vale noutra ligacao, nem fora do TLS 1.3, nem depois de
// se saber que o no conhece o modo novo; o fixo nunca vale pelo gateway.
func TestWhatACredentialIsWorth(t *testing.T) {
	authority := sealedtest.New(t)
	mine, other := authority.Leaf(t, "eu").Certificate[0], authority.Leaf(t, "ladrao").Certificate[0]
	p := model.Pairing{ID: "11111111-2222-4333-8444-555555555555", SharedKey: strings.Repeat("ab", 32), PeerCA: authority.PEM, Channels: []string{"192.0.2.7:8531"}}
	phone := p
	phone.Mobile = true
	updated := phone
	updated.SignatureVersion = signing.ProtocolVersion // guardado na base: vale depois de reiniciar
	bound := func(shown []byte, headers ...string) http.Header {
		header := http.Header{}
		sealedtest.Show(header, p.ID, p.SharedKey, mine)
		if shown != nil {
			from := http.Header{}
			sealedtest.Show(from, p.ID, p.SharedKey, shown)
			header.Set(signing.HeaderClientCertificate, from.Get(signing.HeaderClientCertificate))
		}
		for i := 0; i+1 < len(headers); i += 2 {
			header.Set(headers[i], headers[i+1])
		}
		return header
	}
	fixed := func(headers ...string) http.Header {
		header := http.Header{}
		header.Set(signing.HeaderToken, signing.Token(p.ID, p.SharedKey))
		for i := 0; i+1 < len(headers); i += 2 {
			header.Set(headers[i], headers[i+1])
		}
		return header
	}
	for _, c := range []struct {
		name   string
		header http.Header
		p      model.Pairing
		old    bool // o outro no e antigo
		silent bool // e nao responde
		want   bool
	}{
		{"preso a esta ligacao", bound(nil), p, false, false, true},
		{"capturado, noutra ligacao", bound(other), p, false, false, false},
		{"sem certificado", bound(nil, signing.HeaderClientCertificate, ""), p, false, false, false},
		{"por TLS 1.2", bound(nil, headerTLSVersion, "TLSv1.2"), p, false, false, false},
		{"fixo, de um no novo", fixed(), p, false, false, false},
		{"fixo, de um no que nao responde", fixed(), p, true, true, false},
		{"fixo, de um no antigo", fixed(), p, true, false, true},
		{"fixo, de um no antigo pelo gateway", fixed(headerEntrance, "gateway", headerViaGateway, "1"), p, true, false, false},
		{"fixo, de um celular por atualizar", fixed(headerEntrance, "gateway", headerViaGateway, "1"), phone, true, true, true},
		{"fixo, de um celular atualizado, na rede local", fixed(), updated, true, true, true},
		{"fixo, de um celular atualizado pelo gateway", fixed(headerEntrance, "gateway", headerViaGateway, "1"), updated, true, true, false},
	} {
		server := authority.Edge(t, c.old, http.NotFoundHandler())
		before := reach.Dial
		reach.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
			if c.silent {
				return nil, net.ErrClosed
			}
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		}
		gate := &Gate{Node: &node.Node{}}
		allowed := func(header http.Header) bool {
			shown, ok := shownBy(&http.Request{Header: header})
			return ok && gate.proves(context.Background(), c.p, shown)
		}
		if got := allowed(c.header); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
		// Quem ja mostrou o modo novo nunca mais desce ao fixo.
		if !allowed(bound(nil)) || allowed(fixed()) {
			t.Errorf("%s: desceu de nivel", c.name)
		}
		reach.Dial = before
	}
}
