package exposure

import (
	"context"
	"log"
	"strings"
	"time"

	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/exposure/registry"
)

// automatic diz com que origem se expoem sozinhos os servicos locais: para todos, so para
// os acordos que os recebem, ou nenhuma.
func (s *Service) automatic(ctx context.Context, config map[string]string) (string, error) {
	if registry.AutoExposeEnabled(config) {
		return registry.SourceAuto, nil
	}
	wanted, err := registry.LocalWanted(ctx, s.db)
	if err != nil || !wanted {
		return "", err
	}
	return registry.SourceLocal, nil
}

// Wake volta a ver ja o que se expoe: um acordo mudou.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// StartAutoLoop reconcilia periodicamente para apanhar sites novos do
// nginx-ui enquanto a exposicao automatica estiver ligada.
func (s *Service) StartAutoLoop(ctx context.Context, interval time.Duration) {
	// A primeira volta conta sempre: pode ter sobrado algo de um acordo que ja acabou.
	last := "-"
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		case <-s.wake:
		}
		config, err := dns.HostDNSConfig(ctx, s.db)
		if err != nil {
			continue
		}
		source, err := s.automatic(ctx, config)
		if err != nil {
			continue
		}
		// So reconcilia quando os sites do nginx ou as zonas mudaram, para nao
		// repetir avisos de nomes ignorados a cada ciclo.
		hosts, wildcards := dns.NginxNames(s.root)
		signature := ""
		if source != "" {
			signature = source + "|" + strings.Join(append(hosts, wildcards...), ",") + "|" + config[dns.KeyDomains] + "|" + config[dns.KeyLocalTLDs]
		}
		if signature == last {
			continue
		}
		last = signature
		if _, err := s.Reconcile(ctx); err != nil {
			last = "-" // o que devia sair pode ter ficado: tenta-se outra vez
			log.Printf("[backend] exposicao automatica falhou: %v", err)
		}
	}
}
