package tunnels

import (
	"fmt"
	"strings"

	"bindnet/backend/internal/meshtunnel/zones"
	"bindnet/backend/internal/platform/config"
)

// Os caminhos do tunel, por ordem: a rede local, a internet direta (pelo
// backend, ver meshdirect) e o gateway. Cada um so entra quando o anterior nao
// responde.

const (
	// DirectPath e o prefixo por onde o backend recebe um pedido a levar pela
	// internet direta; segue-se o emparelhamento e o caminho pedido.
	DirectPath = "/_bindnet_direct"
	// GatewayLocation recebe o pedido que o backend nao conseguiu entregar.
	GatewayLocation = "@bindnet_gateway"
	// HeaderNext diz ao backend que ha gateway para onde passar.
	HeaderNext = "X-Bindnet-Next"
	// HeaderSent traz o tempo de ligacao da rede local: um numero quer dizer que
	// o pedido chegou a sair por ela.
	HeaderSent = "X-Bindnet-Sent"
	// HeaderUnsent e a resposta do backend: pode seguir pelo gateway.
	HeaderUnsent = "X-Bindnet-Unsent"
)

// noHop faz o nginx deixar de fora, por 30 s, um canal que nao abriu: com um so
// servidor ele ignora max_fails, e fora de casa cada pedido esperava 3 s. Nada
// escuta nesta porta: recusa logo e passa-se ao caminho seguinte.
// A memoria partilhada poupa a mesma espera a cada processo do nginx.
const noHop = "    server 127.0.0.1:9 backup;\n    zone bindnet_tunnel_%s 64k;\n"

// openWithin e quanto a rede local tem para abrir a ligacao. Com outro caminho a
// seguir e pouco, e no total dos enderecos do no: fora de casa e isto que o
// primeiro pedido espera. Passa de 1 s para sobreviver a perda do primeiro pacote.
func openWithin(tunnel Tunnel) string {
	if tunnel.Direct || tunnel.Gateway != "" {
		return "        proxy_connect_timeout 1300ms;\n        proxy_next_upstream_timeout 1300ms;\n"
	}
	return "        proxy_connect_timeout 3s;\n"
}

// backendFromNginx e o backend visto do contentor do nginx.
const backendFromNginx = "10.91.0.1"

func locations(id string, tunnel Tunnel) string {
	first, direct, gateway := "", "", ""
	if tunnel.Direct {
		direct = directInternet(tunnel)
	}
	if tunnel.Gateway != "" {
		gateway = gatewayProxy(tunnel)
	}
	next := func(name string) string {
		return "        error_page 502 504 = " + name + ";\n        recursive_error_pages on;\n"
	}
	named := ""
	if len(tunnel.Hops) > 0 {
		first = directHop(id, tunnel)
	}
	if direct != "" {
		if gateway != "" {
			direct += next(GatewayLocation)
		}
		if first == "" {
			first = direct
		} else {
			first += next("@bindnet_direct")
			named += "    location @bindnet_direct {\n" + direct + "    }\n"
		}
	}
	if gateway != "" {
		if first == "" {
			first = gateway
		} else {
			if direct == "" {
				first += next(GatewayLocation)
			}
			named += "    location " + GatewayLocation + " {\n" + gateway + "    }\n"
		}
	}
	return "    location / {\n" + first + "    }\n" + named
}

// directInternet entrega o pedido ao backend, que o leva pelo agente deste
// computador. O caminho vai tal como foi pedido, sem ser descodificado.
func directInternet(tunnel Tunnel) string {
	next := ""
	if tunnel.Gateway != "" {
		next = "gateway"
	}
	return tokenHeader(tunnel) + fmt.Sprintf(`        proxy_pass http://%s:%s%s/%s$request_uri;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Bindnet-Host $host;
        proxy_set_header %s "%s";
        proxy_set_header %s $upstream_connect_time;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $tunnel_connection;
        proxy_connect_timeout 3s;
        proxy_read_timeout 300s;
        proxy_buffering off;
`, backendFromNginx, config.Getenv("BACKEND_PORT", "8090"), DirectPath, tunnel.Pairing, HeaderNext, next, HeaderSent)
}

// gatewayGuard nao repete pelo gateway um pedido que muda alguma coisa e que
// outro caminho pode ja ter entregado: da erro a quem pediu.
const gatewayGuard = `        set $bindnet_again "";
        if ($request_method ~ "^(POST|PATCH|LOCK)$") { set $bindnet_again changes; }
        if ($upstream_connect_time ~ "[0-9]") { set $bindnet_again "$bindnet_again-sent"; }
        if ($upstream_http_x_bindnet_unsent = "yes") { set $bindnet_again ""; }
        if ($bindnet_again = "changes-sent") { return 502; }
`

// gatewayProxy leva o pedido ao gateway Pangolin do dono: o Pangolin
// encaminha pelo Host do proprio recurso, por isso o nome pedido segue em
// X-Bindnet-Host e o site do gateway do outro lado escolhe o servico por
// ele. O certificado do gateway e publico e e verificado.
func gatewayProxy(tunnel Tunnel) string {
	gateway := tunnel.Gateway
	authority := strings.TrimPrefix(gateway, "https://")
	return gatewayGuard + tokenHeader(tunnel) + fmt.Sprintf(`        proxy_pass $bindnet_gateway;
        proxy_ssl_server_name on;
        proxy_ssl_name %s;
        proxy_ssl_verify on;
        proxy_ssl_verify_depth 4;
        proxy_ssl_trusted_certificate /etc/ssl/certs/ca-certificates.crt;
        proxy_http_version 1.1;
        proxy_set_header Host %s;
        proxy_set_header X-Bindnet-Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $tunnel_connection;
        proxy_connect_timeout 10s;
        proxy_read_timeout 300s;
        proxy_buffering off;
`, zones.GatewayHost(gateway), authority)
}
