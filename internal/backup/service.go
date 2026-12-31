// Package backup exporta e restaura a configuracao do Bindnet (tabelas de
// configuracao, segredos e saldos - nunca telemetria nem historico) num
// ficheiro cifrado com uma frase-passe, e envia copias agendadas para o
// disco local, WebDAV e/ou Google Drive.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"bindnet/backend/internal/backup/archive"
	"bindnet/backend/internal/backup/handover"
	"bindnet/backend/internal/backup/settings"
	"bindnet/backend/internal/backup/targets"
	"bindnet/backend/internal/blobstore"
	"bindnet/backend/internal/platform/embedded"
)

// Service junta exportacao, cifra e destinos.
type Service struct {
	db    *sql.DB
	areas *embedded.Areas // o que ja vive na base embutida
	local targets.Local
	mu    sync.Mutex // uma copia de cada vez
	// handover entrega as copias a aplicacao integrada e diz se ela as faz.
	handover *handover.Service
	// remote le as copias guardadas nessa aplicacao (nil = nao ha).
	remote RemoteCopies
}

func NewService(db *sql.DB, areas *embedded.Areas, blobs *blobstore.Store) *Service {
	s := &Service{db: db, areas: areas, local: targets.Local{Blobs: blobs}}
	s.handover = handover.NewService(db, s.buildForHandover)
	return s
}

// UseRemote liga a lista de copias guardadas na aplicacao integrada.
func (s *Service) UseRemote(remote RemoteCopies) { s.remote = remote }

// Handover e a entrega de copias a aplicacao integrada.
func (s *Service) Handover() *handover.Service { return s.handover }

// buildForHandover cria a copia a entregar, ja cifrada. Nao espera por uma
// copia ou um restauro em curso: quem pede volta a tentar.
func (s *Service) buildForHandover(ctx context.Context) (string, []byte, error) {
	if !s.mu.TryLock() {
		return "", nil, handover.ErrBusy
	}
	defer s.mu.Unlock()
	cfg, err := settings.Load(ctx, s.db)
	if err != nil {
		return "", nil, err
	}
	data, err := s.Build(ctx, cfg.Passphrase)
	if err == nil && len(data) > targets.MaxBytes {
		err = errors.New("copia maior do que o limite de restauro")
	}
	return fileName(time.Now()), data, err
}

func fileName(now time.Time) string {
	return "bindnet-" + now.UTC().Format("20060102-150405") + ".bnbk"
}

// Build exporta e cifra com a frase-passe dada.
func (s *Service) Build(ctx context.Context, passphrase string) ([]byte, error) {
	snap, err := archive.Export(ctx, s.db, s.areas)
	if err != nil {
		return nil, err
	}
	return archive.Seal(passphrase, snap)
}

func (s *Service) destinations(cfg settings.Config) []targets.Destination {
	var list []targets.Destination
	if cfg.LocalEnabled {
		list = append(list, s.local)
	}
	if cfg.WebDAVURL != "" {
		list = append(list, targets.WebDAV{BaseURL: cfg.WebDAVURL, User: cfg.WebDAVUser, Password: cfg.WebDAVPassword})
	}
	if cfg.GDriveRefreshToken != "" {
		list = append(list, targets.GDrive{ClientID: cfg.GDriveClientID, ClientSecret: cfg.GDriveClientSecret, RefreshToken: cfg.GDriveRefreshToken})
	}
	return list
}
