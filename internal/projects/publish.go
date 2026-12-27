package projects

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"bindnet/backend/internal/nginxsites"
	"bindnet/backend/internal/projects/rules"
	"bindnet/backend/internal/projects/site"
	"bindnet/backend/internal/projects/store"
)

// Request e o pedido de quem tem sessao no painel. O projeto tem de estar entre
// os que o programa de computador viu: nao se publica uma porta qualquer.
type Request struct {
	Key    string `json:"key"`
	Port   int    `json:"port"`
	Name   string `json:"name"`
	Pinned bool   `json:"pinned"`
}

// Publish reserva o dominio. O site nasce quando o programa de computador abrir
// o encaminhador, logo a seguir (serve).
func (s *Service) Publish(ctx context.Context, request Request) (Published, error) {
	name := strings.ToLower(strings.TrimSpace(request.Name))
	if !rules.ValidName(name) {
		return Published{}, fmt.Errorf("%w: o nome leva só letras sem acentos, números e hífens (até 40), e não pode ser um do Bindnet", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	running, _ := s.present()
	at := slices.IndexFunc(running, func(r Running) bool { return r.Key == request.Key && r.Port == request.Port })
	if at < 0 {
		return Published{}, fmt.Errorf("%w: esse projeto já não está a correr neste computador", ErrInvalid)
	}
	published, err := store.List(ctx, s.DB)
	if err != nil {
		return Published{}, err
	}
	for _, p := range published {
		if p.Key == request.Key && p.Port == request.Port {
			return Published{}, fmt.Errorf("%w: já está publicado em %s", ErrConflict, p.Domain)
		}
	}
	zone, err := s.Zone(ctx)
	if err != nil {
		return Published{}, err
	}
	used, err := s.inUse()
	if err != nil {
		return Published{}, err
	}
	domain := name + "." + zone
	if used[domain] {
		return Published{}, fmt.Errorf("%w: %s já é usado por outro site; escolha outro nome", ErrConflict, domain)
	}
	found := running[at]
	p := store.Project{Name: name, Domain: domain, Key: found.Key, Kind: found.Kind, Folder: found.Folder,
		Port: found.Port, HTTPS: found.HTTPS, Pinned: request.Pinned}
	if err := store.Insert(ctx, s.DB, &p); err != nil {
		if errors.Is(err, store.ErrTaken) {
			err = fmt.Errorf("%w: %s já é usado por outro projeto; escolha outro nome", ErrConflict, domain)
		}
		return Published{}, err
	}
	s.alive[p.ID] = s.now()
	return s.published(p, true), nil
}

// inUse sao os nomes que os sites ativos ja atendem.
func (s *Service) inUse() (map[string]bool, error) {
	sites, err := s.Edge.List()
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, active := range sites {
		if !active.Enabled {
			continue
		}
		for _, name := range active.ServerNames {
			names[strings.ToLower(name)] = true
		}
	}
	return names, nil
}

// serve poe a publicacao a atender pelo encaminhador dado. So mexe no nginx
// quando algo mudou: isto corre a cada noticia do programa de computador.
func (s *Service) serve(ctx context.Context, p store.Project, relay Relay) {
	same := p.Port == relay.Port && p.RelayPort == relay.RelayPort && p.HTTPS == relay.HTTPS
	if same && p.LastError == "" && s.checked[p.ID] {
		return
	}
	if p.LastError != "" && s.now().Sub(s.failed[p.ID]) < retryAfter {
		return
	}
	p.Port, p.RelayPort, p.HTTPS, p.LastError = relay.Port, relay.RelayPort, relay.HTTPS, ""
	if err := s.write(ctx, p); err != nil {
		log.Printf("[backend] projeto %s não ficou publicado: %v", p.Domain, err)
		p.LastError, s.failed[p.ID] = "O nginx não aceitou o endereço. A tentar de novo dentro de um minuto.", s.now()
	} else {
		s.checked[p.ID] = true
	}
	if err := store.Update(ctx, s.DB, p); err != nil {
		log.Printf("[backend] projeto %s: %v", p.Domain, err)
	}
}

func (s *Service) write(ctx context.Context, p store.Project) error {
	name := site.FileName(p.Name)
	certificate, key, renewed, err := s.Certs.Ensure(ctx, name, []string{p.Domain})
	if err != nil {
		return fmt.Errorf("certificado: %w", err)
	}
	content := site.Render(site.Spec{Name: p.Name, Domain: p.Domain, CertPath: certificate, KeyPath: key,
		Bridge: s.bridge, Port: p.Port, RelayPort: p.RelayPort, HTTPS: p.HTTPS})
	if current, err := s.Edge.Read(name); err == nil && current == content && !renewed && s.enabled(name) {
		return nil
	}
	if err := s.Edge.Save(ctx, name, content, true); err != nil {
		return err
	}
	log.Printf("[backend] projeto da porta %d publicado em https://%s", p.Port, p.Domain)
	return nil
}

func (s *Service) enabled(name string) bool {
	sites, _ := s.Edge.List()
	return slices.ContainsFunc(sites, func(other nginxsites.Site) bool { return other.Name == name && other.Enabled })
}
