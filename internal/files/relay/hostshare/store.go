package hostshare

import (
	"context"
	"database/sql"
	"log"
	"path"

	"bindnet/backend/internal/files/hostdir"
	"bindnet/backend/internal/files/relay/hub"
)

type record struct {
	ID, Token, Path, Name, Kind string
	Public                      bool
}

// Service guarda as partilhas no Postgres e repoe-nas no relay, com o mesmo link.
type Service struct {
	db   *sql.DB
	host hostdir.HostDir
	hub  *hub.Hub
}

func New(db *sql.DB, host hostdir.HostDir, relay *hub.Hub) *Service {
	return &Service{db: db, host: host, hub: relay}
}

func (s *Service) find(id string) (record, bool) {
	var r record
	err := s.db.QueryRow(`SELECT id, token, path, name, kind, public_link FROM file_host_shares WHERE id = $1`, id).
		Scan(&r.ID, &r.Token, &r.Path, &r.Name, &r.Kind, &r.Public)
	return r, err == nil
}

// Restore repoe no arranque o que estava partilhado. O que desapareceu do disco fica na lista, sem
// conteudo, para se poder retirar.
func (s *Service) Restore(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, token, path, name, kind, public_link FROM file_host_shares ORDER BY created_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.ID, &r.Token, &r.Path, &r.Name, &r.Kind, &r.Public); err != nil {
			return err
		}
		root, entries, err := open(s.host, r.Path, r.Kind)
		if err == nil {
			root.Close()
		} else if r.Kind == "file" {
			entries = []hub.Entry{{Path: path.Base(r.Path)}}
		}
		if _, err := s.hub.RegisterRestore(ClientID, r.ID, r.Token, r.Name, r.Kind, entries); err != nil {
			log.Printf("[backend] ficheiros: partilha do servidor %q nao reposta: %v", r.Name, err)
			continue
		}
		s.hub.SetPublic(r.ID, r.Public)
	}
	return rows.Err()
}

// Forget e Publish acompanham o que o painel faz pelas rotas do relay.
func (s *Service) Forget(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM file_host_shares WHERE id = $1`, id)
	return err
}

func (s *Service) Publish(ctx context.Context, id string, enabled bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE file_host_shares SET public_link = $2 WHERE id = $1`, id, enabled)
	return err
}
