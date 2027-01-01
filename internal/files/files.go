// Package files implementa a partilha de ficheiros na rede local: o
// conteudo vive no MinIO do stack, os metadados no Postgres. O painel
// envia e gere; links publicos (token) descarregam sem login, e caixas de
// rececao temporarias deixam um telemovel enviar ficheiros sem login.
//
// Este pacote e so a fachada: storage guarda, library e boxes servem os links e
// as caixas, relay passa ficheiros em fluxo e peers troca-os com outros nos.
package files

import (
	"context"
	"database/sql"
	"log"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/blobstore"
	"bindnet/backend/internal/files/boxes"
	"bindnet/backend/internal/files/hostdir"
	"bindnet/backend/internal/files/library"
	"bindnet/backend/internal/files/linkrules"
	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/peers"
	"bindnet/backend/internal/files/relay"
	"bindnet/backend/internal/files/relay/hostshare"
	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/pairing"
)

// HostDir e a pasta do host para onde as caixas de rececao copiam.
type HostDir = hostdir.HostDir

// Notifier regista um evento no centro de notificacoes do painel.
type Notifier = storage.Notifier

// Service junta os ficheiros guardados, as caixas de rececao e o relay.
type Service struct {
	store *storage.Service
	boxes *boxes.Service
	relay *relay.Service
	// host partilha por link ficheiros da pasta do servidor.
	host *hostshare.Service
	db   *sql.DB
}

// NewService monta a partilha de ficheiros sobre o Postgres e o disco.
func NewService(db *sql.DB, blobs *blobstore.Store) *Service {
	store := storage.NewService(db, blobs)
	return &Service{db: db, store: store, boxes: boxes.NewService(store), relay: relay.NewService(store)}
}

// UseHostDir liga a pasta do host para onde as caixas de rececao copiam.
func (s *Service) UseHostDir(h HostDir) {
	s.boxes.UseHostDir(h)
	s.host = hostshare.New(s.db, h, s.relay.Hub())
	s.relay.Removed, s.relay.Published = s.host.Forget, s.host.Publish
}

// RunHostShares repoe e serve as partilhas da pasta do servidor, depois de UseHostDir.
func (s *Service) RunHostShares(ctx context.Context) {
	if err := s.host.Restore(ctx); err != nil {
		log.Printf("[backend] ficheiros: falha a repor as partilhas do servidor: %v", err)
	}
	s.host.Run(ctx)
}

// SetNotifier liga as notificacoes (feito no arranque).
func (s *Service) SetNotifier(n Notifier) { s.store.SetNotifier(n) }

// SetKeeper liga a copia temporaria ao que passa (feito no arranque).
func (s *Service) SetKeeper(k storage.Keeper) { s.store.SetKeeper(k) }

// RegisterRoutes regista as rotas do painel (sessao) e as publicas (token
// de 48 hex, sem login: link de download e caixa de rececao).
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, svc *Service, aud *audit.Client) {
	session := func(h http.HandlerFunc) http.HandlerFunc { return auth.RequireSession(admin, h) }
	library.RegisterRoutes(mux, session, admin, svc.store, aud)
	boxes.RegisterRoutes(mux, session, svc.boxes)
	relay.RegisterRoutes(mux, session, svc.relay, aud, admin)
	linkrules.RegisterRoutes(mux, session, svc.store.Links, svc.hasLink, aud, admin)
	storage.RegisterHistoryRoutes(mux, session, svc.store)
	if svc.host != nil {
		gateway := func(r *http.Request) bool { return svc.store.GatewayURL(r.Context()) != "" }
		svc.host.RegisterRoutes(mux, session, gateway, func(r *http.Request, details map[string]any) {
			username, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "file_host_shared", username, details)
		})
	}
}

// hasLink diz se o token e de um ficheiro guardado ou de uma partilha em curso.
func (s *Service) hasLink(r *http.Request, token string) bool {
	if _, ok := s.relay.Hub().ByToken(token); ok {
		return true
	}
	_, err := storage.FileByToken(r.Context(), s.db, token)
	return naming.TokenPattern.MatchString(token) && err == nil
}

// NewPeers liga a troca de ficheiros aos emparelhamentos.
func NewPeers(svc *Service, p *pairing.Service) *peers.Peers { return peers.NewPeers(svc.store, p) }
