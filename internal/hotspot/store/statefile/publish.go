// Package statefile entrega ao hotspot, por ficheiros trocados por rename, a
// configuracao e o historico de canais quando a base embutida esta ligada. Da
// base leva so a senha do Wi-Fi como segredo.
package statefile

import (
	"context"
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	configName, seedName = "hotspot.conf", "channel_history.seed.tsv"
	interval             = 2 * time.Second
)

var state struct {
	sync.Mutex
	config, names *sql.DB // hotspot_config e dns_config
	dir           string  // vazio: o hotspot le a base
}

// Use liga ou desliga a publicacao em dir. Desligada, apaga o que la houver.
func Use(ctx context.Context, config, names *sql.DB, dir string, on bool) {
	state.Lock()
	state.config, state.names, state.dir = config, names, ""
	if on {
		state.dir = dir
	}
	state.Unlock()
	if dir == "" {
		return
	}
	// Uma paragem a meio de uma troca deixaria uma copia com a senha.
	if left, err := filepath.Glob(filepath.Join(dir, ".tmp-*")); err == nil {
		for _, path := range left {
			_ = os.Remove(path)
		}
	}
	if !on {
		for _, name := range []string{configName, seedName} {
			_ = os.Remove(filepath.Join(dir, name))
		}
		return
	}
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		failed := ""
		for {
			message := ""
			if err := Refresh(ctx); err != nil {
				message = err.Error()
			}
			if message != "" && message != failed {
				log.Printf("[backend] aviso: configuracao do hotspot nao publicada: %s", message)
			}
			failed = message
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

// Refresh publica ja o que mudou (nada, sem a base embutida); chama-se antes de
// mandar o hotspot aplicar a configuracao.
func Refresh(ctx context.Context) error {
	state.Lock()
	defer state.Unlock()
	if state.dir == "" {
		return nil
	}
	config, err := lines(ctx, state.config, `SELECT key, value FROM hotspot_config WHERE key NOT LIKE '\_%' ESCAPE '\' ORDER BY key`)
	if err != nil {
		return err
	}
	tlds, err := lines(ctx, state.names, `SELECT key, value FROM dns_config WHERE key = 'DNS_LOCAL_TLDS'`)
	if err != nil {
		return err
	}
	history, err := lines(ctx, state.config, `SELECT wifi_interface, mode, band, channel, success_count, failure_count, last_result
		FROM hotspot_channel_history ORDER BY wifi_interface, mode, band, channel`)
	if err != nil {
		return err
	}
	// O historico primeiro: o hotspot so arranca quando vir a configuracao.
	if err := replace(filepath.Join(state.dir, seedName), history); err != nil {
		return err
	}
	return replace(filepath.Join(state.dir, configName), config+tlds)
}
