// Package tracecopies guarda, por pouco tempo, uma copia do que passa pelo
// backend, para se recuperar o que ja se apagou. Desligada por omissao. A copia
// e um segundo nome do mesmo ficheiro em disco (nada se le nem se escreve de
// novo), sem cifra propria e fora das copias de seguranca. Texto copiado nunca
// se guarda.
package tracecopies

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Settings sao as escolhas do dono; os valores iniciais estao em Defaults.
type Settings struct {
	Enabled    bool     `json:"enabled"`
	KeepHours  int      `json:"keepHours"`
	MaxFileMB  int      `json:"maxFileMb"`
	MaxTotalMB int      `json:"maxTotalMb"`
	FilterMode string   `json:"filterMode"`
	Extensions []string `json:"extensions"`
}

func Defaults() Settings {
	return Settings{KeepHours: 24, MaxFileMB: 50, MaxTotalMB: 1024, FilterMode: "all", Extensions: []string{}}
}

var ErrSettings = fmt.Errorf("valores fora dos limites: 1 a 168 horas, 1 a 128 MB por ficheiro, 1 a 102400 MB no total")

// normalize confere os limites e arruma as extensoes (minusculas, sem ponto).
func normalize(s Settings) (Settings, error) {
	if s.KeepHours < 1 || s.KeepHours > 168 || s.MaxFileMB < 1 || s.MaxFileMB > 128 || s.MaxTotalMB < 1 || s.MaxTotalMB > 102400 ||
		!slices.Contains([]string{"all", "only", "except"}, s.FilterMode) || len(s.Extensions) > 100 {
		return s, ErrSettings
	}
	clean := []string{}
	for _, one := range s.Extensions {
		one = strings.ToLower(strings.TrimLeft(strings.TrimSpace(one), "."))
		if len(one) > 16 || strings.ContainsAny(one, ", /\\") {
			return s, errors.New("extensao invalida: " + one)
		}
		if one != "" && !slices.Contains(clean, one) {
			clean = append(clean, one)
		}
	}
	s.Extensions = clean
	return s, nil
}

// wants diz se um ficheiro com este nome e tamanho se guarda.
func (s Settings) wants(name string, size int64) bool {
	if !s.Enabled || size <= 0 || size > int64(s.MaxFileMB)<<20 || size > int64(s.MaxTotalMB)<<20 {
		return false
	}
	listed := slices.Contains(s.Extensions, strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")))
	return s.FilterMode == "all" || s.FilterMode == "only" && listed || s.FilterMode == "except" && !listed
}

func load(ctx context.Context, db *sql.DB) (Settings, error) {
	s, extensions := Defaults(), ""
	err := db.QueryRowContext(ctx, `SELECT enabled, keep_hours, max_file_mb, max_total_mb, filter_mode, extensions FROM trace_copy_config`).
		Scan(&s.Enabled, &s.KeepHours, &s.MaxFileMB, &s.MaxTotalMB, &s.FilterMode, &extensions)
	if errors.Is(err, sql.ErrNoRows) {
		return Defaults(), nil
	}
	if extensions != "" {
		s.Extensions = strings.Split(extensions, ",")
	}
	return s, err
}

func save(ctx context.Context, db *sql.DB, s Settings) error {
	_, err := db.ExecContext(ctx, `INSERT INTO trace_copy_config (id, enabled, keep_hours, max_file_mb, max_total_mb, filter_mode, extensions)
		VALUES (true, $1, $2, $3, $4, $5, $6) ON CONFLICT (id) DO UPDATE SET enabled = $1, keep_hours = $2, max_file_mb = $3,
		max_total_mb = $4, filter_mode = $5, extensions = $6`,
		s.Enabled, s.KeepHours, s.MaxFileMB, s.MaxTotalMB, s.FilterMode, strings.Join(s.Extensions, ","))
	return err
}
