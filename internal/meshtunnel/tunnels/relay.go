package tunnels

import (
	"regexp"
	"sort"
	"strings"

	"bindnet/backend/internal/meshtunnel/zones"
)

// Repartilha vista por quem usa (A): o tunel leva o pedido ao par (B), e diz-lhe a
// que dono o deve entregar. O TLS deste salto termina em B, que ve o conteudo.

// exceptPattern tira da zona os nomes que outro tunel serve: o nginx escolhe a
// primeira regex que serve, e o mais especifico tem de ganhar.
func exceptPattern(names []string) string {
	if len(names) == 0 {
		return ""
	}
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = regexp.QuoteMeta(name)
	}
	return `(?!(?:[a-z0-9-]+\.)*(?:` + strings.Join(quoted, "|") + `)$)`
}

// Separate junta os tuneis repassados aos diretos sem que dois respondam pelo
// mesmo nome: um repassado cede aos diretos e ao que for mais especifico.
func Separate(direct, relayed []Tunnel) []Tunnel {
	result, domains := append([]Tunnel(nil), direct...), map[string]bool{}
	for _, tunnel := range direct {
		domains[tunnel.Domain] = true
	}
	covered := func(name string) bool {
		for _, tunnel := range direct {
			if zones.Under(name, tunnel.Domain) {
				return true
			}
		}
		return false
	}
	var kept []Tunnel
	for _, tunnel := range relayed {
		if !covered(tunnel.Domain) && !domains[tunnel.Domain] {
			domains[tunnel.Domain] = true
			kept = append(kept, tunnel)
		}
	}
	for _, tunnel := range kept {
		tunnel.Except = nil
		for domain := range domains {
			if domain != tunnel.Domain && zones.Under(domain, tunnel.Domain) {
				tunnel.Except = append(tunnel.Except, domain)
			}
		}
		sort.Strings(tunnel.Except)
		result = append(result, tunnel)
	}
	return result
}
