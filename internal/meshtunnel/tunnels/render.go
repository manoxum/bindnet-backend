package tunnels

import (
	"fmt"
	"regexp"
	"strings"

	"bindnet/backend/internal/meshtunnel/sites"
)

// Render gera o site do tunel de uma zona remota: atende a zona e todos os
// subdominios (server_name em regex, que a descoberta de sites ignora - o
// tunel nao vira "servico local") e reparte os pedidos pelos canais do no
// remoto (round-robin do nginx; um canal que falha sai da roda por 30s e o
// pedido passa ao seguinte). Se nenhum canal responder, segue pela internet
// direta e depois pelo gateway Pangolin do dono (ver next.go).
// Dominio, IPs e gateway ja chegam validados.
func Render(tunnel Tunnel) string {
	id := strings.ReplaceAll(tunnel.Domain, ".", "_")
	serverName := fmt.Sprintf("~^%s(?:[a-z0-9-]+\\.)*%s$", exceptPattern(tunnel.Except), regexp.QuoteMeta(tunnel.Domain))
	certificate, key := sites.CertificatePaths(CertificateName(tunnel))

	var body strings.Builder
	fmt.Fprintf(&body, "# Gerado pelo Bindnet: tunel local para %s (%s) pelos canais %s; gateway: %s.\n# Nao editar a mao: e refeito a partir das rotas da malha.\n",
		tunnel.Domain, oneLine(tunnel.Owner), strings.Join(tunnel.Hops, ", "), orNone(tunnel.Gateway))
	if len(tunnel.Hops) > 0 {
		fmt.Fprintf(&body, "upstream bindnet_tunnel_%s_443 {\n", id)
		for _, hop := range tunnel.Hops {
			fmt.Fprintf(&body, "    server %s:443 max_fails=1 fail_timeout=30s;\n", hop)
		}
		if tunnel.Direct || tunnel.Gateway != "" {
			fmt.Fprintf(&body, noHop, id)
		}
		if tunnel.RelayTo != "" {
			body.WriteString("    keepalive 16;\n") // o salto a mais nao paga outro aperto de mao por pedido
		}
		body.WriteString("}\n")
	}
	for _, tls := range []bool{false, true} {
		body.WriteString("server {\n")
		if tls {
			fmt.Fprintf(&body, "    listen 443 ssl;\n    listen [::]:443 ssl;\n    ssl_certificate %s;\n    ssl_certificate_key %s;\n    ssl_protocols TLSv1.2 TLSv1.3;\n", certificate, key)
		} else {
			body.WriteString("    listen 80;\n    listen [::]:80;\n")
		}
		fmt.Fprintf(&body, "    server_name %s;\n    client_max_body_size 128m;\n", serverName)
		body.WriteString(tunnel.Neighbours.Rules())
		fmt.Fprintf(&body, "    set $tunnel_connection %s;\n    if ($http_upgrade != \"\") { set $tunnel_connection upgrade; }\n", idleConnection(tunnel))
		if tunnel.Gateway != "" {
			fmt.Fprintf(&body, "    resolver 127.0.0.11 valid=30s ipv6=off;\n    resolver_timeout 5s;\n    set $bindnet_gateway %s;\n", tunnel.Gateway)
		}
		body.WriteString(locations(id, tunnel) + "}\n")
	}
	return body.String()
}

// directHop escolhe o salto na rede: ao dono, ou ao par que repassa.
func directHop(id string, tunnel Tunnel) string {
	if tunnel.RelayTo != "" {
		return relayProxy(id, tunnel)
	}
	return directProxy(id, tunnel)
}

// oneLine: o nome vem de outro no; uma quebra de linha sairia do comentario e
// seria configuracao do nginx.
func oneLine(name string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, name)
}

func orNone(value string) string {
	if value == "" {
		return "nenhum"
	}
	return value
}

// directProxy reparte o pedido pelos canais diretos do no remoto, sempre
// em HTTPS (o token do emparelhamento nunca passa em claro), verificando o
// certificado com a CA que o outro no enviou no emparelhamento.
func directProxy(id string, tunnel Tunnel) string {
	verify := "        proxy_ssl_verify off;\n"
	if tunnel.PeerCA != "" {
		verify = fmt.Sprintf("        proxy_ssl_verify on;\n        proxy_ssl_verify_depth 3;\n        proxy_ssl_trusted_certificate %s;\n", tunnel.PeerCA)
	}
	retry := "error timeout http_502 http_503 http_504"
	if tunnel.Direct || tunnel.Gateway != "" {
		// Um 502 do outro nginx e o servico parado: contado como falha do canal,
		// tirava a rede local da roda a todos os servicos desse no.
		retry = "error timeout"
	}
	upstream := fmt.Sprintf("        proxy_pass https://bindnet_tunnel_%s_443;\n        proxy_ssl_server_name on;\n        proxy_ssl_name $host;\n", id) + verify
	return upstream + tokenHeader(tunnel) + `        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $tunnel_connection;
        proxy_connect_timeout 3s;
        proxy_next_upstream ` + retry + `;
        proxy_next_upstream_tries 0;
        proxy_read_timeout 300s;
        proxy_buffering off;
`
}

// tokenHeader envia o token do emparelhamento ao outro no (que o confere
// no auth_request do site exposto ou do gateway).
func tokenHeader(tunnel Tunnel) string {
	if tunnel.Token == "" {
		return ""
	}
	return fmt.Sprintf("        proxy_set_header X-Bindnet-Pairing %s;\n", tunnel.Token) + relayHeaders(tunnel)
}
