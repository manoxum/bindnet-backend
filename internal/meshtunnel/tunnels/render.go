package tunnels

import (
	"fmt"
	"regexp"
	"strings"

	"bindnet/backend/internal/meshtunnel/sites"
)

// Render gera o site do tunel de uma zona remota: atende a zona e todos os
// subdominios (server_name em regex, que a descoberta de sites ignora - o
// tunel nao vira "servico local") e entrega cada pedido ao backend, que o leva ao
// outro no (ver next.go). Dominio, canais e gateway ja chegam validados.
func Render(tunnel Tunnel) string {
	id := strings.ReplaceAll(tunnel.Domain, ".", "_")
	serverName := fmt.Sprintf("~^%s(?:[a-z0-9-]+\\.)*%s$", exceptPattern(tunnel.Except), regexp.QuoteMeta(tunnel.Domain))
	certificate, key := sites.CertificatePaths(CertificateName(tunnel))

	var body strings.Builder
	fmt.Fprintf(&body, "# Gerado pelo Bindnet: tunel local para %s (%s) pelos canais %s; gateway: %s.\n# Nao editar a mao: e refeito a partir das rotas da malha.\n",
		tunnel.Domain, oneLine(tunnel.Owner), strings.Join(tunnel.Hops, ", "), orNone(tunnel.Gateway))
	body.WriteString(backendUpstream(id))
	for _, tls := range []bool{false, true} {
		body.WriteString("server {\n")
		if tls {
			fmt.Fprintf(&body, "    listen 443 ssl;\n    listen [::]:443 ssl;\n    ssl_certificate %s;\n    ssl_certificate_key %s;\n    ssl_protocols TLSv1.2 TLSv1.3;\n", certificate, key)
		} else {
			body.WriteString("    listen 80;\n    listen [::]:80;\n")
		}
		fmt.Fprintf(&body, "    server_name %s;\n    client_max_body_size 128m;\n", serverName)
		body.WriteString(tunnel.Neighbours.Rules())
		body.WriteString("    set $tunnel_connection \"\";\n    if ($http_upgrade != \"\") { set $tunnel_connection upgrade; }\n")
		body.WriteString(location(id, tunnel) + "}\n")
	}
	return body.String()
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
