package meshtunnel

import (
	"context"
	"fmt"
	"log"
	"slices"

	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/exposure"
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/meshtunnel/zones"
	"bindnet/backend/internal/platform/domain"
)

// withLocalNames junta os nomes *.local.com (domain.Shared, mesmo que o dominio base daqui seja outro) dos servicos que o dono deste computador
// escolheu (Pairing.LocalNames) e os de quem lhe da todos os seus (Pairing.AutoLocalNames). O que ja e daqui fica daqui.
func (s *Service) withLocalNames(ctx context.Context, all []tunnels.Tunnel, allowed zones.Scope) ([]tunnels.Tunnel, error) {
	live, err := s.pairings.Live(ctx)
	if err != nil {
		return nil, err
	}
	// Tambem os de quem esta desligado agora: outro no nao lhes herda o nome.
	chosen, auto := map[string][]string{}, map[string][]string{}
	partial, off := 0, 0
	for _, p := range live {
		if p.PeerOfferEnabled && !p.Mobile {
			if !p.PeerOfferLocal {
				partial++
			} else if p.LocalNamesOff {
				off++
			}
		}
		if len(p.LocalNames) > 0 && !p.Mobile {
			chosen[p.ID] = p.LocalNames
		}
		if names := p.AutoLocalNames(); len(names) > 0 {
			auto[p.ID] = names
		}
	}
	if len(chosen)+len(auto) == 0 {
		s.noteLocalNames(0, tunnels.Refusals{}, partial, off)
		return all, nil
	}
	taken, err := s.ownNamesHere(ctx)
	if err != nil {
		return nil, err
	}
	found, refused := tunnels.Aliases(all, domain.Shared, allowed, taken, chosen, auto)
	s.noteLocalNames(len(found), refused, partial, off)
	return append(all, found...), nil
}

// noteLocalNames regista, so quando muda, quantos nomes nascem e porque faltam os outros. So numeros: nem nomes, nem nos.
func (s *Service) noteLocalNames(made int, refused tunnels.Refusals, partial, off int) {
	note := fmt.Sprintf("nomes *.%s: %d criado(s), %d recusado(s) por ja serem daqui, %d por dois nos os terem, %d sem nome proprio; %d no(s) sem partilhar tudo, %d com os automaticos desligados",
		domain.Shared, made, refused.Taken, refused.Disputed, refused.Bare, partial, off)
	if note != s.localNamesNote {
		s.localNamesNote = note
		log.Printf("[backend] %s", note)
	}
}

// ownNamesHere sao os nomes que ja tem dono neste computador: painel, sites do nginx,
// registos postos a mao e zonas locais abaixo de domain.Shared.
func (s *Service) ownNamesHere(ctx context.Context) ([]string, error) {
	hosts, wildcards := dns.NginxNames(s.root)
	taken := slices.Concat(domain.Reserved(), domain.ReservedShared(), hosts, wildcards)
	config, err := dns.HostDNSConfig(ctx, s.db)
	if err != nil {
		return nil, err
	}
	taken = append(taken, slices.DeleteFunc(exposure.LocalTLDs(config[dns.KeyLocalTLDs]), func(zone string) bool {
		return !tunnels.Below(zone, domain.Shared)
	})...)
	// Os dinamicos nascem de uma simples pergunta ao DNS: nao sao escolha de ninguem.
	rows, err := s.db.QueryContext(ctx, `SELECT hostname FROM local_dns_records WHERE source <> 'dynamic'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		taken = append(taken, name)
	}
	return taken, rows.Err()
}
