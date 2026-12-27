package access

import (
	"context"
	"net"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/pairing/netaddr"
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
	if !(&Gate{}).Authorize(context.Background(), r) {
		t.Fatal("o browser deste computador tem de passar")
	}
}
