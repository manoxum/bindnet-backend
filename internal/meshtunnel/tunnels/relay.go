package tunnels

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"bindnet/backend/internal/meshtunnel/zones"
	"bindnet/backend/internal/pairing"
)

// Repartilha vista por quem usa (A): o tunel leva o pedido ao par (B), pela
// mesma entrada dos celulares (nome em X-Bindnet-Host), e diz-lhe a que dono o
// deve entregar. O TLS deste salto termina em B, que ve o conteudo.

// relayHeaders diz ao par quem e o dono. Num tunel direto apaga os dois
// cabecalhos: quem usa este computador nao pode falar em nome de outro no.
func relayHeaders(tunnel Tunnel) string {
	to := `""`
	if tunnel.RelayTo != "" {
		to = tunnel.RelayTo
	}
	return "        proxy_set_header X-Bindnet-Relay-To " + to + ";\n        proxy_set_header X-Bindnet-Relay-For \"\";\n"
}

// idleConnection mantem aberta a ligacao ao par que repassa.
func idleConnection(tunnel Tunnel) string {
	if tunnel.RelayTo != "" {
		return `""`
	}
	return "close"
}

// relayProxy leva o pedido ao canal direto do par. Um 502 do par quer dizer que
// o dono nao respondeu: repetir por outro IP do mesmo par nao adianta.
func relayProxy(id string, tunnel Tunnel) string {
	return fmt.Sprintf(`        proxy_pass https://bindnet_tunnel_%s_443;
        proxy_ssl_server_name on;
        proxy_ssl_name %[2]s;
        proxy_ssl_verify on;
        proxy_ssl_verify_depth 3;
        proxy_ssl_trusted_certificate %[3]s;
%[4]s        proxy_http_version 1.1;
        proxy_set_header Host %[2]s;
        proxy_set_header X-Bindnet-Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $tunnel_connection;
        proxy_connect_timeout 3s;
        proxy_next_upstream error timeout;
        proxy_read_timeout 300s;
        proxy_buffering off;
`, id, pairing.DirectDomain, tunnel.PeerCA, tokenHeader(tunnel))
}

// exceptPattern tira da zona os nomes que outro tunel serve: o nginx escolhe a
// primeira regex que serve, e o mais especifico tem de ganhar.
func exceptPattern(names []string) string {
	if len(names) == 0 {
		return ""
	}
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = regexp.QuoteMeta(name)
	}
	return `(?!(?:[a-z0-9-]+\.)*(?:` + strings.Join(quoted, "|") + `)$)`
}

// Separate junta os tuneis repassados aos diretos sem que dois respondam pelo
// mesmo nome: um repassado cede aos diretos e ao que for mais especifico.
func Separate(direct, relayed []Tunnel) []Tunnel {
	result, domains := append([]Tunnel(nil), direct...), map[string]bool{}
	for _, tunnel := range direct {
		domains[tunnel.Domain] = true
	}
	covered := func(name string) bool {
		for _, tunnel := range direct {
			if zones.Under(name, tunnel.Domain) {
				return true
			}
		}
		return false
	}
	var kept []Tunnel
	for _, tunnel := range relayed {
		if !covered(tunnel.Domain) && !domains[tunnel.Domain] {
			domains[tunnel.Domain] = true
			kept = append(kept, tunnel)
		}
	}
	for _, tunnel := range kept {
		tunnel.Except = nil
		for domain := range domains {
			if domain != tunnel.Domain && zones.Under(domain, tunnel.Domain) {
				tunnel.Except = append(tunnel.Except, domain)
			}
		}
		sort.Strings(tunnel.Except)
		result = append(result, tunnel)
	}
	return result
}
