package statefile

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
