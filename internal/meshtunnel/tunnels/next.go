package tunnels

import (
	"fmt"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/platform/config"
)

// O nginx so atende o nome neste computador. Quem leva o pedido ao outro no e o
// backend (ver meshdirect), pela rede local, pela internet direta ou pelo gateway,
// sempre por dentro do mesmo TLS entre os dois nos: o nginx nao sabe provar o
// token de uma ligacao nem falar TLS por dentro de outra.

const (
	// DirectPath e o prefixo por onde o backend recebe um pedido a levar a outro
	// no; segue-se o emparelhamento e o caminho pedido.
	DirectPath = "/_bindnet_direct"
	// HeaderHost traz o nome pedido.
	HeaderHost = "X-Bindnet-Host"
)

// backendFromNginx e o backend visto do nginx.
var backendFromNginx = config.HostAddress()

func upstreamName(id string) string { return "bindnet_tunnel_" + id }

// backendUpstream guarda abertas umas poucas ligacoes ao backend.
func backendUpstream(id string) string {
	return fmt.Sprintf("upstream %s {\n    server %s:%s;\n    keepalive 4;\n}\n", upstreamName(id), backendFromNginx, config.Getenv("BACKEND_PORT", "8090"))
}

// location entrega o pedido ao backend. O caminho vai tal como foi pedido, sem ser
// descodificado. Num tunel direto apaga-se quem e o dono: quem usa este computador
// nao pode falar em nome de outro no.
func location(id, host string, tunnel Tunnel) string {
	owner := `""`
	if tunnel.RelayTo != "" {
		owner = tunnel.RelayTo
	}
	return fmt.Sprintf(`    location / {
        proxy_pass http://%[1]s%[2]s/%[3]s$request_uri;
        proxy_http_version 1.1;
        proxy_set_header Host %[11]s;
        proxy_set_header %[4]s %[11]s;
        proxy_set_header %[5]s %[6]s;
        proxy_set_header %[7]s %[8]s;
        proxy_set_header %[9]s "";
        proxy_set_header %[10]s "";
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $tunnel_connection;
        proxy_connect_timeout 3s;
        proxy_read_timeout 300s;
        proxy_request_buffering off;
        proxy_buffering off;
        proxy_next_upstream off;
    }
`, upstreamName(id), DirectPath, tunnel.Pairing, HeaderHost, pairing.HeaderEdge, tunnel.Token, pairing.HeaderRelayTo, owner, pairing.HeaderRelayFor, pairing.HeaderToken, host)
}
