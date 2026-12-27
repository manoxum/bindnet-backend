// Package store guarda os projetos publicados (dev_projects).
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// ErrTaken: o dominio ja e de outra publicacao.
var ErrTaken = errors.New("domínio ocupado")

// Project e uma publicacao.
type Project struct {
	ID, Name, Domain, Key, Kind, Folder string
	Port, RelayPort                     int
	HTTPS, Pinned                       bool
	LastError                           string
}

const columns = `id::text, name, domain, project_key, kind, folder, port, relay_port, https, pinned, last_error`

func List(ctx context.Context, db *sql.DB) ([]Project, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+columns+` FROM dev_projects ORDER BY created_at, domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Domain, &p.Key, &p.Kind, &p.Folder, &p.Port, &p.RelayPort, &p.HTTPS, &p.Pinned, &p.LastError); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func Insert(ctx context.Context, db *sql.DB, p *Project) error {
	err := db.QueryRowContext(ctx, `INSERT INTO dev_projects (name, domain, project_key, kind, folder, port, https, pinned)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (domain) DO NOTHING RETURNING id::text`,
		p.Name, p.Domain, p.Key, p.Kind, p.Folder, p.Port, p.HTTPS, p.Pinned).Scan(&p.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTaken
	}
	return err
}

// Update grava o que muda depois de criada: onde atende, se e fixa e o erro.
func Update(ctx context.Context, db *sql.DB, p Project) error {
	_, err := db.ExecContext(ctx, `UPDATE dev_projects SET port = $2, relay_port = $3, https = $4, pinned = $5, last_error = $6
		WHERE id::text = $1`, p.ID, p.Port, p.RelayPort, p.HTTPS, p.Pinned, p.LastError)
	return err
}

// Delete apaga a publicacao e o que so existia por causa dela: o endereco
// dinamico do nome e as versoes do certificado, ja revogadas (os projetos vao e
// vem, e encheriam a lista de revogados).
func Delete(ctx context.Context, db *sql.DB, p Project, certificate string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, step := range []struct{ query, value string }{
		{`DELETE FROM local_dns_records WHERE source = 'dynamic' AND hostname = $1`, strings.ToLower(p.Domain)},
		{`DELETE FROM certificates WHERE revoked_at IS NOT NULL AND name = $1`, certificate},
		{`DELETE FROM dev_projects WHERE id::text = $1`, p.ID},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.value); err != nil {
			return err
		}
	}
	return tx.Commit()
}
