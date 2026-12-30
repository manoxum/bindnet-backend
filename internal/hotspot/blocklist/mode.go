package blocklist

import (
	"context"
	"database/sql"

	"bindnet/backend/internal/hotspot/store/settings"
)

// LiveMode e como o bloqueio se aplica agora: por cabo nao ha como expulsar o aparelho do Wi-Fi
// do router, por isso "deauth" corta o trafego. Sem saber o modo, corta tambem.
func LiveMode(ctx context.Context, db *sql.DB, mode string) string {
	config, err := settings.Get(ctx, db)
	if err != nil || settings.Wired(config) {
		return "traffic"
	}
	return mode
}
