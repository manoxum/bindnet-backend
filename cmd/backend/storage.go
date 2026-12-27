package main

import (
	"context"
	"database/sql"
	"log"

	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/platform/embedded"
)

// openAreas prepara a base embutida. Sem BINDNET_EMBEDDED_STORE tudo continua no
// PostgreSQL. O ficheiro fica no volume admin_data, que so o backend monta.
func openAreas(ctx context.Context, postgres *sql.DB) *embedded.Areas {
	areas, err := embedded.OpenAreas(ctx, postgres,
		config.Getenv("BINDNET_EMBEDDED_PATH", "/data/bindnet.db"),
		config.Getenv("BINDNET_EMBEDDED_STORE", embedded.ModeOff))
	if err != nil {
		log.Fatalf("[backend] erro ao preparar a base embutida: %v", err)
	}
	return areas
}
