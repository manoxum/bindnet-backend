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

func TestRenderBalancesAcrossAllChannels(t *testing.T) {
	tunnel := Tunnel{Domain: "ahmed.bnet.com", Owner: "Ahmed", Hops: []string{"10.234.2.140", "192.168.15.1"}, Token: "id.tok", PeerCA: "/etc/nginx/ssl/bindnet-peer-id/ca.crt"}
	site := Render(tunnel)
	if strings.Contains(site, ":80 ") || strings.Contains(site, "proxy_pass http://") {
		t.Fatalf("o token nunca pode seguir em HTTP simples:\n%s", site)
	}
	for _, want := range []string{
		"upstream bindnet_tunnel_ahmed_bnet_com_443 {",
		"server 10.234.2.140:443 max_fails=1 fail_timeout=30s;",
		"server 192.168.15.1:443 max_fails=1 fail_timeout=30s;",
		"proxy_set_header X-Bindnet-Pairing id.tok;",
		"proxy_ssl_verify on;",
		"proxy_ssl_trusted_certificate /etc/nginx/ssl/bindnet-peer-id/ca.crt;",
		`server_name ~^(?:[a-z0-9-]+\.)*ahmed\.bnet\.com$;`,
		"proxy_pass https://bindnet_tunnel_ahmed_bnet_com_443;",
		"proxy_ssl_name $host;",
		"ssl_certificate /etc/nginx/ssl/" + CertificateName(tunnel) + "/server.crt;",
		"proxy_next_upstream error timeout http_502 http_503 http_504;",
	} {
		if !strings.Contains(site, want) {
			t.Fatalf("site sem %q:\n%s", want, site)
		}
	}
}

func TestRenderRelayAsksThePeerForTheOwner(t *testing.T) {
	owner := strings.Repeat("c", 32)
	site := Render(Tunnel{Domain: "app.c.bnet.com", Owner: "C\n}\nserver {", Via: "B", Hops: []string{"10.0.0.2"}, Token: "id.tok", RelayTo: owner, PeerCA: "/ca.crt"})
	for _, want := range []string{"X-Bindnet-Relay-To " + owner + ";", `X-Bindnet-Relay-For "";`, "proxy_ssl_name mesh-direct.bindnet.internal;", "proxy_ssl_verify on;", "X-Bindnet-Host $host;", "keepalive 16;"} {
		if !strings.Contains(site, want) {
			t.Errorf("falta %q:\n%s", want, site)
		}
	}
	if strings.Count(site, "\nserver {") != 2 || strings.Count(site, "\n}\n") != 3 {
		t.Errorf("o nome do dono saiu do comentario:\n%s", site)
	}
	// Um tunel direto nunca deixa este computador falar em nome de outro no.
	if direct := Render(Tunnel{Domain: "app.c.bnet.com", Hops: []string{"10.0.0.2"}, Token: "id.tok"}); !strings.Contains(direct, `X-Bindnet-Relay-To "";`) || !strings.Contains(direct, `X-Bindnet-Relay-For "";`) {
		t.Errorf("tunel direto sem limpar a repartilha:\n%s", direct)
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
