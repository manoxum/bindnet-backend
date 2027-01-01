// Package exposure publica servicos locais (sites do nginx-ui) na malha
// Bindnet com um nome sob a zona da malha deste no (DOMAINS), por exemplo
// tomatos.xcosta.bnet.com. O DNS ja resolve qualquer nome dessa zona para
// este no e a malha ja anuncia a zona aos vizinhos; aqui so se cria o site
// nginx que atende o nome novo, repassando ao servico original.
package exposure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/exposure/naming"
	"bindnet/backend/internal/exposure/registry"
	"bindnet/backend/internal/exposure/sites"
	"bindnet/backend/internal/workerapi"
)

// ErrConflict e ErrInvalid separam os erros do operador (409/400) das
// falhas internas.
var (
	ErrConflict = errors.New("conflito")
	ErrInvalid  = errors.New("pedido inválido")
)

// Service cria e remove exposicoes: certificado da CA local, site nginx,
// registro no Postgres e reload validado do nginx (nginx -t antes).
type Service struct {
	db         *sql.DB
	worker     *workerapi.Client
	root       string
	ensureCert func(name string, domains []string) error
	mu         sync.Mutex
	wake       chan struct{}
	// exclude: sites que a exposicao automatica nunca leva a malha.
	exclude func(context.Context) map[string]bool
}

// SetExclude deixa de fora da exposicao automatica os projetos em
// desenvolvimento: levar um a malha e uma escolha explicita.
func (s *Service) SetExclude(exclude func(context.Context) map[string]bool) { s.exclude = exclude }

func (s *Service) dropExcluded(ctx context.Context, desired map[string]string) {
	if s.exclude == nil {
		return
	}
	excluded := s.exclude(ctx)
	maps.DeleteFunc(desired, func(_, service string) bool { return excluded[service] })
}

func NewService(db *sql.DB, worker *workerapi.Client, ensureCert func(string, []string) error) *Service {
	return &Service{db: db, worker: worker, root: dns.NginxConfigRoot(), ensureCert: ensureCert, wake: make(chan struct{}, 1)}
}

func (s *Service) config(ctx context.Context) (map[string]string, []string, error) {
	config, err := dns.HostDNSConfig(ctx, s.db)
	if err != nil {
		return nil, nil, err
	}
	return config, naming.MeshZones(config[dns.KeyDomains]), nil
}

func (s *Service) activate(ctx context.Context, config map[string]string) error {
	return s.worker.Call(ctx, http.MethodPost, "/edge/activate", dns.HostRoutes(s.root, config), nil)
}

// isExposureName informa se o nome e servido por um site de exposicao.
func isExposureName(root, name string) bool {
	_, err := os.Stat(filepath.Join(root, "sites-available", sites.FileName(name)))
	return err == nil
}

// serviceKind diz se service e um site local do nginx-ui e se e uma zona
// curinga (*.service), que se expoe como *.fqdn.
func serviceKind(root, service string) (wildcard bool, ok bool) {
	hosts, zones := dns.NginxNames(root)
	for _, zone := range zones {
		if zone == service {
			return true, true
		}
	}
	for _, host := range hosts {
		if host == service {
			return false, true
		}
	}
	return false, false
}

// prepare valida um pedido e grava o certificado e o site, sem ativar.
// Devolve se a exposicao e de zona (curinga).
func (s *Service) prepare(ctx context.Context, service, fqdn string, zones []string, taken map[string]bool) (bool, error) {
	wildcard, ok := serviceKind(s.root, service)
	if !ok {
		return false, fmt.Errorf("%w: %s não é um serviço local do nginx-ui", ErrInvalid, service)
	}
	active, originTLS, err := sites.Info(s.root, service, wildcard)
	if err == nil && wildcard && !active {
		// So um site desligado declara a zona (*.servico): conta o que atende o proprio nome.
		wildcard = false
		active, originTLS, err = sites.Info(s.root, service, false)
	}
	if err != nil {
		return false, err
	}
	if isExposureName(s.root, service) {
		return false, fmt.Errorf("%w: %s já é uma exposição na malha", ErrInvalid, service)
	}
	if naming.InZone(service, zones) {
		return false, fmt.Errorf("%w: %s já está na zona da malha", ErrInvalid, service)
	}
	if taken[fqdn] {
		return false, fmt.Errorf("%w: %s já está exposto", ErrConflict, fqdn)
	}
	if used, _, err := sites.Info(s.root, fqdn, wildcard); err != nil {
		return false, err
	} else if used {
		return false, fmt.Errorf("%w: %s já é atendido por outro site do nginx", ErrConflict, fqdn)
	}
	if !active {
		return false, fmt.Errorf("%w: %s não está ativo no nginx (sites-enabled)", ErrInvalid, service)
	}
	domains := []string{fqdn}
	if wildcard {
		domains = append(domains, "*."+fqdn)
	}
	if err := s.ensureCert(fqdn, domains); err != nil {
		return false, fmt.Errorf("falha ao emitir o certificado de %s: %w", fqdn, err)
	}
	return wildcard, sites.Write(s.root, fqdn, sites.Render(fqdn, service, originTLS, wildcard))
}

func takenNames(items []registry.Exposure) map[string]bool {
	taken := map[string]bool{}
	for _, item := range items {
		taken[item.FQDN] = true
	}
	return taken
}
