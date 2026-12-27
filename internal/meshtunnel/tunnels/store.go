package tunnels

import (
	"context"
	"database/sql"
	"strings"

	"bindnet/backend/internal/meshtunnel/sites"
)

// A base diz ao dns-provider que tuneis existem; o site do nginx serve-os.

const siteFilePrefix = "bindnet-tunnel-"

func siteFileName(domain string) string { return siteFilePrefix + domain }

// SiteContent devolve o site de tunel gravado (vazio se nao existir).
func SiteContent(root, domain string) string {
	return sites.Content(root, siteFileName(domain))
}

// WriteSite grava o site do tunel de domain (ver Write).
func WriteSite(root, domain, content string) error {
	return sites.Write(root, siteFileName(domain), content)
}

func RemoveSite(root, domain string) error {
	return sites.Remove(root, siteFileName(domain))
}

func splitList(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

// LoadRoutes le as rotas da malha publicadas pelo dns-provider.
func LoadRoutes(ctx context.Context, db *sql.DB) ([]RemoteRoute, error) {
	rows, err := db.QueryContext(ctx, `SELECT domain, owner, COALESCE(owner_fingerprint, ''), next_hop, COALESCE(array_to_string(next_hops, ','), ''), owner_gateway, source, state FROM discover_routes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var routes []RemoteRoute
	for rows.Next() {
		var route RemoteRoute
		var hops string
		if err := rows.Scan(&route.Domain, &route.Owner, &route.OwnerFP, &route.NextHop, &hops, &route.Gateway, &route.Source, &route.State); err != nil {
			return nil, err
		}
		route.NextHops = splitList(hops)
		routes = append(routes, route)
	}
	return routes, rows.Err()
}

func List(ctx context.Context, db *sql.DB) ([]Tunnel, error) {
	rows, err := db.QueryContext(ctx, `SELECT domain, owner, COALESCE(array_to_string(hops, ','), ''), gateway, via FROM mesh_tunnels ORDER BY domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tunnels := []Tunnel{}
	for rows.Next() {
		var tunnel Tunnel
		var hops string
		if err := rows.Scan(&tunnel.Domain, &tunnel.Owner, &hops, &tunnel.Gateway, &tunnel.Via); err != nil {
			return nil, err
		}
		tunnel.Hops = splitList(hops)
		tunnels = append(tunnels, tunnel)
	}
	return tunnels, rows.Err()
}

func Upsert(ctx context.Context, db *sql.DB, tunnel Tunnel) error {
	_, err := db.ExecContext(ctx, `INSERT INTO mesh_tunnels (domain, owner, hops, gateway, via, updated_at)
VALUES ($1, $2, COALESCE(string_to_array(NULLIF($3, ''), ','), '{}'), $4, $5, CURRENT_TIMESTAMP)
ON CONFLICT (domain) DO UPDATE SET owner = EXCLUDED.owner, hops = EXCLUDED.hops, gateway = EXCLUDED.gateway, via = EXCLUDED.via, updated_at = CURRENT_TIMESTAMP`,
		tunnel.Domain, tunnel.Owner, strings.Join(tunnel.Hops, ","), tunnel.Gateway, tunnel.Via)
	return err
}

func Delete(ctx context.Context, db *sql.DB, domain string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM mesh_tunnels WHERE domain = $1`, domain)
	return err
}
