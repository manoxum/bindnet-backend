// Package statefile entrega ao hotspot, por ficheiros trocados por rename, o que
// ele precisa de saber quando a base embutida esta ligada: a configuracao e, uma
// vez, o historico de canais. Da base leva so a senha do Wi-Fi como segredo.
package statefile

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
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

// Refresh publica ja o que mudou; sem a base embutida nao faz nada. Quem manda o
// hotspot aplicar a configuracao chama-o antes.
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

// lines devolve uma linha por registo, com os campos separados por tabulacoes.
func lines(ctx context.Context, db *sql.DB, query string) (string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return "", err
	}
	var out strings.Builder
	values := make([]sql.NullString, len(columns))
	targets := make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return "", err
		}
		for i, value := range values {
			if i > 0 {
				out.WriteByte('\t')
			}
			out.WriteString(clean.Replace(value.String))
		}
		out.WriteByte('\n')
	}
	return out.String(), rows.Err()
}

// replace troca o ficheiro por rename, so se o conteudo mudou.
func replace(path, content string) error {
	if current, err := os.ReadFile(path); err == nil && string(current) == content {
		return nil
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("criar ficheiro: %w", err)
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(content)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
