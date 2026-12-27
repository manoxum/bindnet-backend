package exposure

import (
	"bindnet/backend/internal/exposure/naming"
	"bindnet/backend/internal/exposure/registry"
	"bindnet/backend/internal/exposure/sites"
)

// Exposure e um servico local publicado na malha com outro nome.
type Exposure = registry.Exposure

// LocalTLDs le DNS_LOCAL_TLDS ja normalizado.
func LocalTLDs(raw string) []string { return naming.LocalTLDs(raw) }

// AuthorizeLocation e o bloco nginx que pergunta ao backend se o pedido pode
// passar (ver sites.AuthorizeLocation).
func AuthorizeLocation(hostVar, entrance string) string {
	return sites.AuthorizeLocation(hostVar, entrance)
}

// ConnectionHeaders diz ao backend o que o nginx viu da ligacao de quem pede.
func ConnectionHeaders(indent string) string { return sites.ConnectionHeaders(indent) }
