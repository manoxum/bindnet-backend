package meshtunnel

import (
	"context"
	"slices"

	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/exposure"
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/platform/domain"
)

// withLocalNames junta os nomes *.<dominio local> dos servicos que o dono deste computador
// escolheu (Pairing.LocalNames) e os de quem lhe da todos os seus (Pairing.AutoLocalNames). O que ja e daqui fica daqui.
func (s *Service) withLocalNames(ctx context.Context, all []tunnels.Tunnel) ([]tunnels.Tunnel, error) {
	live, err := s.pairings.Live(ctx)
	if err != nil {
		return nil, err
	}
	// Tambem os de quem esta desligado agora: outro no nao lhes herda o nome.
	chosen, auto := map[string][]string{}, map[string][]string{}
	for _, p := range live {
		if len(p.LocalNames) > 0 && !p.Mobile {
			chosen[p.ID] = p.LocalNames
		}
		if names := p.AutoLocalNames(); len(names) > 0 {
			auto[p.ID] = names
		}
	}
	if len(chosen)+len(auto) == 0 {
		return all, nil
	}
	taken, err := s.ownNamesHere(ctx)
	if err != nil {
		return nil, err
	}
	return append(all, tunnels.Aliases(all, domain.Base(), taken, chosen, auto)...), nil
}

// ownNamesHere sao os nomes que ja tem dono neste computador: painel, sites do nginx,
// registos postos a mao e zonas locais abaixo do dominio.
func (s *Service) ownNamesHere(ctx context.Context) ([]string, error) {
	hosts, wildcards := dns.NginxNames(s.root)
	taken := append(append(domain.Reserved(), hosts...), wildcards...)
	config, err := dns.HostDNSConfig(ctx, s.db)
	if err != nil {
		return nil, err
	}
	taken = append(taken, slices.DeleteFunc(exposure.LocalTLDs(config[dns.KeyLocalTLDs]), func(zone string) bool {
		return !tunnels.Below(zone, domain.Base())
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
