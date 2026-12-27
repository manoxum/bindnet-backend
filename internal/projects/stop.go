package projects

import (
	"context"
	"errors"
	"log"
	"time"

	"bindnet/backend/internal/nginxsites"
	"bindnet/backend/internal/projects/site"
	"bindnet/backend/internal/projects/store"
)

// Stop retira o site, o certificado e o registo, por esta ordem: se o nginx nao
// largar o site, a publicacao continua na lista para se poder repetir.
func (s *Service) Stop(ctx context.Context, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	published, err := store.List(ctx, s.DB)
	if err != nil {
		return "", err
	}
	p, found := find(published, id)
	if !found {
		return "", ErrNotFound
	}
	return p.Domain, s.stop(ctx, p)
}

func (s *Service) stop(ctx context.Context, p store.Project) error {
	name := site.FileName(p.Name)
	if err := s.Edge.SetEnabled(ctx, name, false); err != nil && !errors.Is(err, nginxsites.ErrNotFound) {
		return err
	}
	if err := s.Edge.Delete(ctx, name); err != nil && !errors.Is(err, nginxsites.ErrNotFound) {
		return err
	}
	if err := s.Certs.Remove(ctx, name); err != nil {
		return err
	}
	if err := store.Delete(ctx, s.DB, p, name); err != nil {
		return err
	}
	delete(s.alive, p.ID)
	delete(s.failed, p.ID)
	delete(s.checked, p.ID)
	log.Printf("[backend] projeto %s deixou de estar publicado", p.Domain)
	return nil
}

// Pin fixa a publicacao (fica mesmo com o projeto parado) ou volta a torna-la temporaria.
func (s *Service) Pin(ctx context.Context, id string, pinned bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	published, err := store.List(ctx, s.DB)
	if err != nil {
		return "", err
	}
	p, found := find(published, id)
	if !found {
		return "", ErrNotFound
	}
	p.Pinned = pinned
	return p.Domain, store.Update(ctx, s.DB, p)
}

// Run retira as temporarias que deixaram de correr e renova os certificados.
func (s *Service) Run(ctx context.Context, tick time.Duration) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	renewed := s.now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		s.sweep(ctx)
		if s.now().Sub(renewed) > 12*time.Hour {
			renewed = s.now()
			s.renew(ctx)
		}
	}
}

func (s *Service) sweep(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	published, err := store.List(ctx, s.DB)
	if err != nil {
		return
	}
	for _, p := range published {
		// Depois de um arranque do backend conta-se a partir de agora.
		if s.alive[p.ID].IsZero() {
			s.alive[p.ID] = s.now()
		}
		if p.Pinned || s.now().Sub(s.alive[p.ID]) < goneAfter {
			continue
		}
		if err := s.stop(ctx, p); err != nil {
			log.Printf("[backend] projeto %s por retirar: %v", p.Domain, err)
			continue
		}
		s.Record("project_expired", map[string]any{"domain": p.Domain, "port": p.Port})
	}
}

func (s *Service) renew(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	published, err := store.List(ctx, s.DB)
	if err != nil {
		return
	}
	changed := false
	for _, p := range published {
		if p.RelayPort == 0 {
			continue
		}
		_, _, renewed, err := s.Certs.Ensure(ctx, site.FileName(p.Name), []string{p.Domain})
		if err != nil {
			log.Printf("[backend] renovação do certificado de %s falhou: %v", p.Domain, err)
		}
		changed = changed || renewed
	}
	if changed {
		if err := s.Edge.Reload(ctx); err != nil {
			log.Printf("[backend] nginx não recarregou após renovar os certificados dos projetos: %v", err)
		}
	}
}
