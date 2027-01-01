// Package keeping guarda em panel_config os nos e telefones a que se volta a ligar sozinho.
package keeping

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"net/netip"
)

const key = "pairing_direct_links"

// Kept sao os ultimos enderecos e a porta deste computador (muitos NAT repetem-na). Um
// endereco vazio e de quem so se alcancou pela malha.
type Kept struct {
	Port   int                       `json:"port"`
	Peers  map[string]netip.AddrPort `json:"peers"`
	Phones map[string]netip.AddrPort `json:"phones,omitempty"`
}

// Copy da uma copia que se pode mudar.
func (k Kept) Copy() Kept {
	next := Kept{k.Port, maps.Clone(k.Peers), maps.Clone(k.Phones)}
	if next.Peers == nil {
		next.Peers = map[string]netip.AddrPort{}
	}
	if next.Phones == nil {
		next.Phones = map[string]netip.AddrPort{}
	}
	return next
}

// Load le o que ficou guardado; false sem nada que se entenda.
func Load(ctx context.Context, db *sql.DB) (saved Kept, ok bool) {
	var text string
	ok = db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&text) == nil && json.Unmarshal([]byte(text), &saved) == nil
	return saved, ok
}

// Save grava-o.
func Save(db *sql.DB, kept Kept) {
	text, _ := json.Marshal(kept)
	_, _ = db.Exec(`INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, key, string(text))
}
