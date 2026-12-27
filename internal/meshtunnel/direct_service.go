package meshtunnel

import (
	"context"
	"fmt"

	"bindnet/backend/internal/meshtunnel/entrances"
	"bindnet/backend/internal/meshtunnel/sites"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/platform/config"
)

// syncDirect garante o site do canal direto; changed pede reload do nginx.
func (s *Service) syncDirect(ctx context.Context, settings map[string]string) (changed bool, err error) {
	names, plain, err := s.phoneNames(ctx)
	if err != nil {
		return false, err
	}
	computers, err := s.directNames(ctx, settings)
	if err != nil {
		return false, err
	}
	names = entrances.MergeNames(computers, names)
	site := entrances.RenderDirect(names, plain, config.Getenv("BACKEND_PORT", "8090"))
	if sites.Content(s.root, entrances.DirectSiteName) == site {
		return false, nil
	}
	if err := s.ensureCert(entrances.DirectCertificateName, []string{pairing.DirectDomain}); err != nil {
		return false, fmt.Errorf("falha ao emitir o certificado do canal direto: %w", err)
	}
	return true, sites.Write(s.root, entrances.DirectSiteName, site)
}

// directNames sao os nomes a abrir aos computadores que chegam pela internet
// direta: o agente so entrega ligacoes a este canal. Os mesmos do gateway, e
// cada pedido passa pela mesma autorizacao. Sem nenhum, nada se abre.
func (s *Service) directNames(ctx context.Context, settings map[string]string) ([]entrances.Name, error) {
	if s.pairings == nil {
		return nil, nil
	}
	direct, err := s.pairings.DirectServices(ctx)
	if err != nil || len(direct) == 0 {
		return nil, err
	}
	live, err := s.pairings.Live(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range live {
		if !p.Mobile && direct[p.ID] {
			return s.ownNames(ctx, settings)
		}
	}
	return nil, nil
}
