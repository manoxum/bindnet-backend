package peerca

import (
	"context"
	"database/sql"
	"net"
	neturl "net/url"
	"strings"
)

// knownPeerHosts devolve os canais e gateways dos emparelhamentos ativos e os canais
// das rotas da malha. O valor e a CA que esse no entregou no emparelhamento, por
// canal assinado; fica vazio para os nos conhecidos so pelas rotas.
func knownPeerHosts(ctx context.Context, db *sql.DB) (map[string]string, error) {
	hosts := map[string]string{}
	add := func(value, ca string) {
		value = strings.TrimSpace(value)
		if gateway := gatewayOrigin(value); gateway != "" {
			value = gateway
		} else if host, _, err := net.SplitHostPort(value); err == nil {
			value = strings.ToLower(host)
		} else {
			value = strings.ToLower(value)
		}
		if known, seen := hosts[value]; value != "" && (!seen || known == "") {
			hosts[value] = ca
		}
	}
	rows, err := db.QueryContext(ctx, `SELECT unnest(channels), peer_ca FROM mesh_pairings WHERE state = 'active'
UNION SELECT peer_gateway, peer_ca FROM mesh_pairings WHERE state = 'active' AND peer_gateway <> ''
UNION SELECT next_hop, '' FROM discover_routes
UNION SELECT unnest(next_hops), '' FROM discover_routes
UNION SELECT owner_gateway, '' FROM discover_routes WHERE owner_gateway <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var value, ca string
		if err := rows.Scan(&value, &ca); err != nil {
			return nil, err
		}
		add(value, ca)
	}
	return hosts, rows.Err()
}

// gatewayOrigin devolve https://host[:porta] de um endereco de gateway
// Pangolin (peer configurado pela URL), ou "" para host:porta.
func gatewayOrigin(value string) string {
	u, err := neturl.Parse(strings.TrimSpace(value))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || (u.Path != "" && u.Path != "/") {
		return ""
	}
	return "https://" + strings.ToLower(u.Host)
}
