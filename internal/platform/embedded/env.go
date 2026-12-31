package embedded

import (
	"context"
	"database/sql"
	"log"
	"path/filepath"

	"bindnet/backend/internal/platform/config"
)

// FromEnv prepara a base embutida segundo BINDNET_EMBEDDED_STORE; sem ela tudo
// continua no PostgreSQL. O ficheiro fica na pasta privada do backend (DATA_DIR):
// o volume admin_data, que so o backend monta, ou a pasta da instalacao nativa.
// Um erro para o arranque.
func FromEnv(ctx context.Context, postgres *sql.DB) *Areas {
	areas, err := OpenAreas(ctx, postgres, filepath.Join(config.DataDir(), "bindnet.db"),
		config.Getenv("BINDNET_EMBEDDED_STORE", ModeOff))
	if err != nil {
		log.Fatalf("[backend] erro ao preparar a base embutida: %v", err)
	}
	return areas
}
