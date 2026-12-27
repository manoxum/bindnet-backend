package tunnels

import (
	"strings"
	"testing"
)

func TestCertificateNameChangesWithCoverage(t *testing.T) {
	a := Tunnel{Domain: "ahmed.bnet.com", Names: []string{"ahmed.bnet.com"}}
	b := Tunnel{Domain: "ahmed.bnet.com", Names: []string{"ahmed.bnet.com", "flowcore.ahmed.bnet.com"}}
	if CertificateName(a) == CertificateName(b) {
		t.Fatal("nomes novos tem de gerar um certificado novo (o antigo nao os cobre)")
	}
	if !strings.HasPrefix(CertificateName(a), "ahmed.bnet.com-") {
		t.Fatalf("certificateName = %s", CertificateName(a))
	}
}

// Tudo segue pelo backend: o nginx nao guarda nenhum token que valha noutro no,
// nem liga ele proprio a outro computador.
func TestTheEdgeNeverSpeaksToAnotherNode(t *testing.T) {
	tunnel := Tunnel{Domain: "ahmed.bnet.com", Owner: "Ahmed", Hops: []string{"10.234.2.140", "192.168.15.1"}, Gateway: "https://ahmed.example.org", Pairing: "id", Token: "segredo"}
	site := Render(tunnel)
	for _, want := range []string{
		"server 10.91.0.1:8090;",
		"proxy_pass http://bindnet_tunnel_ahmed_bnet_com/_bindnet_direct/id$request_uri;",
		"proxy_set_header X-Bindnet-Edge segredo;",
		`proxy_set_header X-Bindnet-Pairing "";`,
		`proxy_set_header X-Bindnet-Relay-To "";`,
		`proxy_set_header X-Bindnet-Relay-For "";`,
		"proxy_set_header X-Bindnet-Host $host;",
		`server_name ~^(?:[a-z0-9-]+\.)*ahmed\.bnet\.com$;`,
		"ssl_certificate /etc/nginx/ssl/" + CertificateName(tunnel) + "/server.crt;",
	} {
		if !strings.Contains(site, want) {
			t.Errorf("site sem %q:\n%s", want, site)
		}
	}
	if rest := site[strings.Index(site, "upstream"):]; strings.Contains(rest, "10.234.2.140") || strings.Contains(rest, "ahmed.example.org") || strings.Contains(rest, "https://") {
		t.Errorf("o nginx liga a outro computador:\n%s", site)
	}
}

func TestRenderRelayAsksThePeerForTheOwner(t *testing.T) {
	owner := strings.Repeat("c", 32)
	site := Render(Tunnel{Domain: "app.c.bnet.com", Owner: "C\n}\nserver {", Via: "B", Hops: []string{"10.0.0.2"}, Token: "id.tok", RelayTo: owner})
	for _, want := range []string{"X-Bindnet-Relay-To " + owner + ";", `X-Bindnet-Relay-For "";`, "X-Bindnet-Host $host;"} {
		if !strings.Contains(site, want) {
			t.Errorf("falta %q:\n%s", want, site)
		}
	}
	if strings.Count(site, "\nserver {") != 2 || strings.Count(site, "\n}\n") != 3 {
		t.Errorf("o nome do dono saiu do comentario:\n%s", site)
	}
}

func TestSeparateGivesEachNameOneTunnel(t *testing.T) {
	direct := []Tunnel{{Domain: "app.c.bnet.com"}, {Domain: "d.bnet.com"}}
	relayed := []Tunnel{{Domain: "app.c.bnet.com", Via: "B"}, {Domain: "loja.d.bnet.com", Via: "B"}, {Domain: "c.bnet.com", Via: "B"}, {Domain: "x.e.bnet.com", Via: "B"}, {Domain: "x.e.bnet.com", Via: "F"}}
	got := map[string]Tunnel{}
	for _, tunnel := range Separate(direct, relayed) {
		if _, twice := got[tunnel.Domain]; twice {
			t.Fatalf("%s em dois tuneis", tunnel.Domain)
		}
		got[tunnel.Domain] = tunnel
	}
	if len(got) != 4 || got["app.c.bnet.com"].Via != "" || got["x.e.bnet.com"].Via != "B" {
		t.Fatalf("ficaram %+v", got)
	}
	pattern := Render(got["c.bnet.com"])
	if !strings.Contains(pattern, `(?!(?:[a-z0-9-]+\.)*(?:app\.c\.bnet\.com)$)`) {
		t.Fatalf("a zona repassada ficou com o nome do tunel direto:\n%s", pattern)
	}
}
