// Package projects publica num dominio local, com HTTPS, um projeto que a
// pessoa tem a correr no proprio computador (vite, django, um contentor...).
//
// O backend esta num contentor e nao ve as portas do computador: quem as ve, e
// quem encaminha as que so atendem em 127.0.0.1, e o programa de computador, que
// se apresenta em PUT /api/projects/computer (computer.go). O destino do site e
// sempre a ponte do Bindnet: nenhum pedido escolhe outro endereco, por isso isto
// nao serve de passagem para outras maquinas.
package projects

import (
	"bindnet/backend/internal/platform/config"
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"bindnet/backend/internal/nginxsites"
	"bindnet/backend/internal/projects/store"
)

// Bridge e este computador visto do nginx e do backend (rede "proxy" do compose).
var Bridge = config.HostAddress()

const (
	// awayAfter: sem noticias do programa de computador ha este tempo, deu-se por fechado.
	awayAfter = 20 * time.Second
	// goneAfter: quanto espera uma publicacao temporaria com o projeto parado.
	// Chega para reiniciar o projeto ou o programa sem perder o endereco.
	goneAfter = 3 * time.Minute
	// retryAfter: intervalo entre tentativas quando o nginx recusou o site.
	retryAfter = time.Minute
)

var (
	ErrInvalid   = errors.New("pedido inválido")
	ErrNotFound  = errors.New("publicação não encontrada")
	ErrConflict  = errors.New("conflito")
	ErrElsewhere = errors.New("os projetos só se publicam no computador onde o Bindnet está instalado")
)

// Edge e o que se usa do nginxsites.Manager (nginx -t e reversao incluidos).
type Edge interface {
	List() ([]nginxsites.Site, error)
	Read(name string) (string, error)
	Save(ctx context.Context, name, content string, enable bool) error
	SetEnabled(ctx context.Context, name string, enabled bool) error
	Delete(ctx context.Context, name string) error
	Reload(ctx context.Context) error
}

// Certificates emite e retira os certificados da CA local.
type Certificates interface {
	Ensure(ctx context.Context, name string, domains []string) (certPath, keyPath string, renewed bool, err error)
	Remove(ctx context.Context, name string) error
}

type Options struct {
	DB    *sql.DB
	Edge  Edge
	Certs Certificates
	// Zone e a zona local dos dominios novos (local.com, por omissao).
	Zone func(context.Context) (string, error)
	// Record regista na auditoria o que o Bindnet decide sozinho.
	Record func(event string, details map[string]any)
}

type Service struct {
	Options
	bridge string
	now    func() time.Time

	mu sync.Mutex
	// computers: os programas de computador desta maquina, pelo segredo que provaram.
	computers map[string]*computer
	// alive: quando se viu cada publicacao a correr pela ultima vez.
	alive map[string]time.Time
	// failed: ultima recusa do nginx; checked: sites ja conferidos desde o arranque.
	failed  map[string]time.Time
	checked map[string]bool
}

func NewService(o Options) *Service {
	if o.Record == nil {
		o.Record = func(string, map[string]any) {}
	}
	return &Service{Options: o, bridge: Bridge, now: time.Now, computers: map[string]*computer{},
		alive: map[string]time.Time{}, failed: map[string]time.Time{}, checked: map[string]bool{}}
}

// Domains sao os dominios publicados; a exposicao automatica na malha salta-os.
func (s *Service) Domains(ctx context.Context) map[string]bool {
	domains := map[string]bool{}
	published, _ := store.List(ctx, s.DB)
	for _, p := range published {
		domains[p.Domain] = true
	}
	return domains
}

func find(published []store.Project, id string) (store.Project, bool) {
	for _, p := range published {
		if p.ID == id {
			return p, true
		}
	}
	return store.Project{}, false
}
