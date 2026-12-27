package apps

import (
	"context"
	"fmt"
	"log"

	"bindnet/backend/internal/apps/catalog"
)

// Request e o que a pessoa pediu no painel.
type Request struct {
	// Replace desativa os sites que ja servem o dominio.
	Replace bool `json:"replace"`
	// Backup da a aplicacao a permissao de fazer as copias do Bindnet. Sem
	// valor (painel antigo), fica como estava.
	Backup *bool `json:"backup"`
}

// Integrate executa a integracao completa (idempotente: repetir refaz o
// site, renova o token e volta a entregá-lo). Se outro site ja serve o
// dominio, devolve *ConflictError; com replace, desativa esses sites (ficam
// guardados e voltam quando a integracao e removida) e segue.
func (s *Service) Integrate(ctx context.Context, appID string, request Request) (View, error) {
	entry, ok := catalog.Find(appID)
	if !ok {
		return View{}, ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	scanned, err := s.scan(ctx)
	if err != nil {
		return View{}, fmt.Errorf("varrimento das aplicações: %w", err)
	}
	instance, ok := pickInstance(scanned, appID)
	if !ok {
		return View{}, fmt.Errorf("%w: %s não tem deploy ligado à rede wnet", ErrInvalid, entry.Name)
	}
	if !instance.Running {
		return View{}, fmt.Errorf("%w: o container %s está parado", ErrInvalid, instance.Container)
	}
	zone, err := s.PrimaryZone(ctx)
	if err != nil {
		return View{}, err
	}
	subdomain := instance.Subdomain
	if subdomain == "" {
		subdomain = entry.Subdomain
	}
	domain := subdomain + "." + zone
	conflicts, err := s.conflictingSites(domain, appID)
	if err != nil {
		return View{}, err
	}
	if len(conflicts) > 0 && !request.Replace {
		return View{}, &ConflictError{Domain: domain, Sites: conflicts}
	}
	records, err := s.records(ctx)
	if err != nil {
		return View{}, err
	}
	previous := records[appID]
	replaced, err := s.replaceSites(ctx, conflicts)
	if err != nil {
		return View{}, err
	}
	if err := s.publish(ctx, appID, domain, instance); err != nil {
		_ = s.restoreSites(ctx, replaced)
		return View{}, err
	}

	r := record{AppID: appID, Container: instance.Container, Domain: domain, TokenID: previous.TokenID, Status: StatusIntegrated,
		ReplacedSites: mergeNames(previous.ReplacedSites, replaced), BackupKey: previous.BackupKey, BackupState: previous.BackupState}
	if entry.UsesToken && instance.Pair != "" {
		backup := previous.Backup
		if request.Backup != nil {
			backup = *request.Backup
		}
		tokenID, token, err := s.issueToken(ctx, entry.Name+" (integração automática)", backup)
		if err != nil {
			return View{}, fmt.Errorf("token de integração: %w", err)
		}
		if accepted, err := s.pair(ctx, domain, instance.Pair, token, backup); err != nil {
			_ = s.revoke(ctx, tokenID)
			r.Status, r.LastError = StatusPairFailed, err.Error()
			log.Printf("[backend] entrega do token a %s falhou: %v", appID, err)
		} else {
			if previous.TokenID != "" && previous.TokenID != tokenID {
				_ = s.revoke(ctx, previous.TokenID)
			}
			r.TokenID, r.BackupKey, r.BackupState = tokenID, accepted.Backup.Key, accepted.Backup.State
		}
	}
	if err := s.save(ctx, r); err != nil {
		return View{}, err
	}
	views, err := s.List(ctx)
	if err != nil {
		return View{}, err
	}
	for _, view := range views {
		if view.ID == appID {
			return view, nil
		}
	}
	return View{}, ErrNotFound
}
