package tunnels

import (
	"strings"
	"testing"

	"bindnet/backend/internal/meshtunnel/zones"
)

func TestDesiredTunnelsUseOwnerGateway(t *testing.T) {
	routes := []RemoteRoute{
		// So pelo gateway (canal configurado pela URL): o tunel existe sem IP.
		{Domain: "ahmed.bnet.com", Owner: "Ahmed", NextHop: "https://ahmed.example.org", NextHops: []string{"https://ahmed.example.org"}, Source: "https://ahmed.example.org", State: "ok"},
		// Canal direto + gateway anunciado pelo dono (a dois saltos).
		{Domain: "ana.bnet.com", Owner: "Ana", NextHop: "10.0.0.9", Gateway: "https://ana.example.org", Source: "10.0.0.9:8531", State: "ok"},
		// Gateway dentro da malha e recusado; sem canal IP nao ha tunel.
		{Domain: "mau.bnet.com", Owner: "Mau", NextHop: "https://x.xcosta.bnet.com", Gateway: "https://evil.bnet.com", Source: "https://x.xcosta.bnet.com", State: "ok"},
	}
	got := Desired(routes, zones.New([]string{"xcosta.bnet.com"}, []string{"local.com"}))
	if len(got) != 2 {
		t.Fatalf("esperava 2 tuneis, veio %+v", got)
	}
	if got[0].Domain != "ahmed.bnet.com" || len(got[0].Hops) != 0 || got[0].Gateway != "https://ahmed.example.org" {
		t.Fatalf("tunel so por gateway inesperado: %+v", got[0])
	}
	if got[1].Domain != "ana.bnet.com" || strings.Join(got[1].Hops, ",") != "10.0.0.9" || got[1].Gateway != "https://ana.example.org" {
		t.Fatalf("tunel com gateway de reserva inesperado: %+v", got[1])
	}
}

// Quem leva o pedido ao outro no e o backend, por dentro do TLS dos dois. Haja os
// caminhos que houver, o nginx nunca fala com o par nem com o gateway dele: por la o
// token e o conteudo iam a vista.
func TestRenderNeverTalksToThePeer(t *testing.T) {
	lan, gateway := []string{"192.0.2.9"}, "https://ana.example.org:8443"
	for name, tunnel := range map[string]Tunnel{
		"todos":           {Hops: lan, Direct: true, Gateway: gateway},
		"sem gateway":     {Hops: lan, Direct: true},
		"so a direta":     {Direct: true},
		"sem rede local":  {Direct: true, Gateway: gateway},
		"no antigo":       {Hops: lan, Gateway: gateway},
		"so a rede local": {Hops: lan},
		"so o gateway":    {Gateway: gateway},
	} {
		tunnel.Domain, tunnel.Pairing, tunnel.Token = "ana.bnet.com", "par", "segredo"
		_, site, _ := strings.Cut(Render(tunnel), "upstream ") // o comentario diz os caminhos
		for text, times := range map[string]int{
			"proxy_pass http://bindnet_tunnel_ana_bnet_com/_bindnet_direct/par$request_uri;": 2, // HTTP e HTTPS
			"proxy_pass ":            2,
			"server 10.91.0.1:8090;": 1,
			"    server ":            1,
			"proxy_set_header X-Bindnet-Edge segredo;": 2,
			`proxy_set_header X-Bindnet-Relay-To "";`:  2,
			`proxy_set_header X-Bindnet-Relay-For "";`: 2,
			`proxy_set_header X-Bindnet-Pairing "";`:   2,
			"proxy_next_upstream off;":                 2, // um pedido que muda dados nao se repete
			"192.0.2.9":                                0,
			"example.org":                              0,
			"error_page":                               0,
			"backup":                                   0,
		} {
			if got := strings.Count(site, text); got != times {
				t.Errorf("%s: %q aparece %d vezes, esperado %d\n%s", name, text, got, times, site)
			}
		}
	}
}
