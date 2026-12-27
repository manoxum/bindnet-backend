package access

import (
	"net"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/netaddr"
)

// Aceitar so a internet direta nao deixa passar pedidos pela rede local nem
// pelo gateway, nem com um cabecalho de entrada inventado.
func TestDirectInternetNeverAuthorizesARequest(t *testing.T) {
	netaddr.IsHostOwn = func(ip net.IP) bool { return ip.String() == "10.91.0.1" }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	only := []string{media.P2P}
	for _, c := range []struct{ ip, header, value string }{
		{"192.168.1.7", "", ""},
		{"10.91.0.1", headerEntrance, media.Gateway},
		{"10.91.0.1", headerViaGateway, "1"},
		{"192.168.1.7", headerEntrance, media.P2P},
		{"203.0.113.9", "", ""},
	} {
		r := httptest.NewRequest("GET", "/api/mesh/pairing/authorize", nil)
		r.Header.Set(headerOriginalIP, c.ip)
		if c.header != "" {
			r.Header.Set(c.header, c.value)
		}
		if medium := mediumOf(r); medium == "" || medium == media.P2P || allows(only, medium) {
			t.Fatalf("%+v passou como %q", c, medium)
		}
	}
	if allows(only, media.P2P) || !allows(only, "") {
		t.Fatal("regra da internet direta")
	}
}
