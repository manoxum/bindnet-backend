// Package recovery recupera para uma base embutida nova os dados de um
// PostgreSQL do Bindnet, com a mesma importacao que o backend faz ao ligar
// BINDNET_EMBEDDED_STORE. O PostgreSQL so e lido.
package recovery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"bindnet/backend/internal/platform/embedded"
)

// FileName e o nome que o backend procura em DATA_DIR.
const FileName = "bindnet.db"

// Options diz onde escrever.
type Options struct {
	Dir       string
	Overwrite bool // substituir um bindnet.db que ja la esteja
	DryRun    bool // fazer tudo numa pasta temporaria e nao deixar nada
}

// Run importa e confere. Qualquer falha deixa o destino como estava.
func Run(ctx context.Context, postgres *sql.DB, options Options) (Report, error) {
	target := filepath.Join(options.Dir, FileName)
	parent := "" // na simulacao, a pasta temporaria do sistema
	if !options.DryRun {
		if options.Dir == "" {
			return Report{}, errors.New("falta a pasta de destino")
		}
		if err := checkTarget(target, options.Overwrite); err != nil {
			return Report{}, err
		}
		if err := os.MkdirAll(options.Dir, 0o700); err != nil {
			return Report{}, err
		}
		parent = options.Dir // ao lado do destino, para a troca ser um rename
	}
	work, err := os.MkdirTemp(parent, ".bindnet-migrate-*")
	if err != nil {
		return Report{}, err
	}
	defer os.RemoveAll(work)
	if err := restrict(work); err != nil {
		return Report{}, fmt.Errorf("restringir o acesso a pasta: %w", err)
	}
	built := filepath.Join(work, FileName)
	report, err := build(ctx, postgres, built)
	if err != nil || options.DryRun {
		return report, err
	}
	// Outra vez: o destino pode ter aparecido entretanto.
	if err := checkTarget(target, options.Overwrite); err != nil {
		return Report{}, err
	}
	for _, leftover := range []string{target + "-wal", target + "-shm"} {
		if err := os.Remove(leftover); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Report{}, err
		}
	}
	if err := os.Rename(built, target); err != nil {
		return Report{}, err
	}
	return report, restrict(target)
}

func checkTarget(target string, overwrite bool) error {
	for _, path := range []string{target, target + "-wal", target + "-shm"} {
		_, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !overwrite {
			return fmt.Errorf("ja existe %s: escolha outra pasta ou use --overwrite", path)
		}
	}
	return nil
}

func build(ctx context.Context, postgres *sql.DB, path string) (Report, error) {
	areas, err := embedded.OpenAreas(ctx, postgres, path, embedded.ModeOn)
	if err != nil {
		return Report{}, err
	}
	report, err := inspect(ctx, postgres, areas)
	// Fechar junta o WAL ao ficheiro, que e o que se muda de sitio.
	if closeErr := areas.Close(); err == nil {
		err = closeErr
	}
	return report, err
}
