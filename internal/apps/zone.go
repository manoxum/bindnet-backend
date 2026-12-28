package apps

import (
	"bindnet/backend/internal/platform/domain"
	"context"
	"strings"

	"bindnet/backend/internal/dns"
)

// PrimaryZone escolhe a zona local dos dominios das aplicacoes: o dominio base
// quando configurado (padrao), senao o primeiro TLD local com ponto, senao
// o primeiro TLD.
func (s *Service) PrimaryZone(ctx context.Context) (string, error) {
	config, err := dns.HostDNSConfig(ctx, s.db)
	if err != nil {
		return "", err
	}
	return pickZone(config[dns.KeyLocalTLDs]), nil
}

func pickZone(raw string) string {
	var first, dotted string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		zone := strings.Trim(strings.TrimLeft(strings.ToLower(strings.TrimSpace(part)), "*."), ".")
		if zone == "" {
			continue
		}
		if zone == domain.Base() {
			return zone
		}
		if first == "" {
			first = zone
		}
		if dotted == "" && strings.Contains(zone, ".") {
			dotted = zone
		}
	}
	switch {
	case dotted != "":
		return dotted
	case first != "":
		return first
	}
	return domain.Base()
}
