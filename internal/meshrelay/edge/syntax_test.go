package edge

import (
	"fmt"
	"path/filepath"
	"testing"

	"bindnet/backend/internal/exposure/sites"
	"bindnet/backend/internal/meshtunnel/entrances"
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/meshtunnel/tunnels/neighbours"
	"bindnet/backend/internal/pairing"
)

// TestPrepareSyntax grava um site por cada combinacao de caminhos, tal como o
// Bindnet os gera, para o `nginx -t` de verdade os conferir (ver run.sh).
func TestPrepareSyntax(t *testing.T) {
	node := filepath.Join(root(t), "syntax")
	ca := newAuthority(t, "CA")
	save := func(name, content string) { write(t, filepath.Join(node, "conf.d", name+".conf"), content) }
	for paths := 1; paths < 8; paths++ {
		for _, relayed := range []string{"", fpC} {
			tunnel := tunnels.Tunnel{Domain: fmt.Sprintf("p%d%s.bnet.com", paths, map[bool]string{true: "r"}[relayed != ""]), Owner: "Ana", Pairing: idAB, Token: pairing.EdgeToken(idAB, key), RelayTo: relayed, Direct: paths&2 != 0, Neighbours: neighbours.List{Refused: []string{refused}}}
			if paths&1 != 0 {
				tunnel.Hops = []string{ipB, ipC}
			}
			if paths&4 != 0 {
				tunnel.Gateway = "https://ana.example.org:8443"
			}
			ca.issue(t, node, tunnels.CertificateName(tunnel), tunnel.Domain, "*."+tunnel.Domain)
			save(tunnel.Domain, tunnels.Render(tunnel))
		}
	}
	ca.issue(t, node, entrances.DirectCertificateName, pairing.DirectDomain)
	save("direct", entrances.RenderDirect([]entrances.Name{{Name: service}}, []entrances.Name{{Name: "velho.local"}}, "8090"))
	ca.issue(t, node, entrances.GatewayCertificateName, entrances.GatewayDomain)
	save("gateway", entrances.RenderGateway("https://b.example.org", []entrances.Name{{Name: service}}, nil, "8531", "8090"))
	ca.issue(t, node, service, service)
	save(service, sites.Render(service, "svc.local.com", false, false))
}
