package exposure

import (
	"bindnet/backend/internal/platform/domain"
	"context"
	"log"
	"slices"

	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/exposure/naming"
	"bindnet/backend/internal/exposure/registry"
	"bindnet/backend/internal/exposure/sites"
)

// Exposicao automatica: com MESH_AUTO_EXPOSE=true, cada servico local sob um
// TLD local ganha o nome <subdominio>.<zona da malha> (admin.drcae.local.com
// -> admin.drcae.xcosta.bnet.com). Os nomes do proprio Bindnet ficam de fora; nomes que ja tem dono no nginx tambem.

// ReconcileResult resume o que uma reconciliacao mudou.
type ReconcileResult struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Skipped []string `json:"skipped"`
}

// desiredAuto calcula service -> fqdn das exposicoes automaticas.
func desiredAuto(hosts []string, localTLDs, zones []string) map[string]string {
	desired := map[string]string{}
	if len(zones) == 0 {
		return desired
	}
	for _, host := range hosts {
		if slices.Contains(domain.Reserved(), host) || naming.InZone(host, zones) {
			continue
		}
		name, ok := naming.AutoName(host, localTLDs)
		if !ok {
			continue
		}
		if fqdn, err := naming.BuildFQDN(name, zones[0]); err == nil {
			desired[fqdn] = host
		}
	}
	return desired
}

// Reconcile aplica o estado automatico: cria as exposicoes que faltam e
// remove as automaticas que deixaram de valer (ou todas, se desligado).
func (s *Service) Reconcile(ctx context.Context) (ReconcileResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := ReconcileResult{Added: []string{}, Removed: []string{}, Skipped: []string{}}
	config, zones, err := s.config(ctx)
	if err != nil {
		return result, err
	}
	existing, err := registry.List(ctx, s.db)
	if err != nil {
		return result, err
	}
	desired := map[string]string{}
	source, err := s.automatic(ctx, config)
	if err != nil {
		return result, err
	}
	if source != "" {
		hosts, wildcards := dns.NginxNames(s.root)
		desired = desiredAuto(append(hosts, wildcards...), naming.LocalTLDs(config[dns.KeyLocalTLDs]), zones)
		s.dropExcluded(ctx, desired)
	}

	taken := takenNames(existing)
	for _, item := range existing {
		if item.Source != registry.SourceAuto && item.Source != registry.SourceLocal {
			continue
		}
		if desired[item.FQDN] == item.Service {
			if item.Source != source {
				if err := registry.SetSource(ctx, s.db, item.FQDN, source); err != nil {
					return result, err
				}
			}
			continue
		}
		if err := sites.Remove(s.root, item.FQDN); err != nil {
			return result, err
		}
		if err := registry.Delete(ctx, s.db, item.FQDN); err != nil {
			return result, err
		}
		delete(taken, item.FQDN)
		result.Removed = append(result.Removed, item.FQDN)
	}
	for fqdn, service := range desired {
		if taken[fqdn] {
			continue
		}
		wildcard, err := s.prepare(ctx, service, fqdn, zones, taken)
		if err != nil {
			_ = sites.Remove(s.root, fqdn)
			log.Printf("[backend] exposicao automatica de %s ignorada: %v", service, err)
			result.Skipped = append(result.Skipped, fqdn)
			continue
		}
		if err := registry.Insert(ctx, s.db, registry.Exposure{FQDN: fqdn, Service: service, Source: source, Wildcard: wildcard}); err != nil {
			_ = sites.Remove(s.root, fqdn)
			return result, err
		}
		taken[fqdn] = true
		result.Added = append(result.Added, fqdn)
	}
	if len(result.Added) == 0 && len(result.Removed) == 0 {
		return result, nil
	}
	if err := s.activate(ctx, config); err != nil {
		for _, fqdn := range result.Added {
			_ = sites.Remove(s.root, fqdn)
			_ = registry.Delete(ctx, s.db, fqdn)
		}
		return result, err
	}
	log.Printf("[backend] exposicao automatica: %d adicionada(s), %d removida(s)", len(result.Added), len(result.Removed))
	return result, nil
}
