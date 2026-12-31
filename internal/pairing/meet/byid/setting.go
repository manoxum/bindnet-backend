package byid

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"net"
	"net/netip"
	"strings"

	"bindnet/backend/internal/pairing/dht"
)

// key: em panel_config; sem linha esta desligado.
const key = "pairing_find_by_id"

// Enabled: o dono ligou «Encontrar pelo ID pela internet».
func Enabled(ctx context.Context, db *sql.DB) bool {
	var value string
	return db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&value) == nil && value == "true"
}

// SetEnabled grava a escolha.
func SetEnabled(ctx context.Context, db *sql.DB, on bool) error {
	value := "false"
	if on {
		value = "true"
	}
	_, err := db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, key, value)
	return err
}

var routers = []string{"router.bittorrent.com:6881", "dht.transmissionbt.com:6881", "router.utorrent.com:6881"}

func resolve(ctx context.Context) []netip.AddrPort {
	all := []netip.AddrPort{}
	for _, router := range routers {
		host, port, _ := net.SplitHostPort(router)
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
		number, _ := net.LookupPort("udp", port)
		if err == nil && len(ips) > 0 {
			all = append(all, netip.AddrPortFrom(ips[0].Unmap(), uint16(number)))
		}
	}
	return all
}

// keys sao a chave de presenca e a de batidas do ID.
func keys(id string) (presence, knocks dht.Hash) {
	number := strings.ReplaceAll(id, " ", "")
	return sha1.Sum([]byte("bindnet-dht-v1:" + number)), sha1.Sum([]byte("bindnet-dht-v1:knock:" + number))
}
