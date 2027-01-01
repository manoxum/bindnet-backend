package tunnels

import (
	"slices"
	"strings"

	"bindnet/backend/internal/meshtunnel/zones"
)

// sensitive sao nomes que os sistemas procuram sozinhos ou que passariam pelo painel.
var sensitive = []string{"admin", "autoconfig", "autodiscover", "isatap", "localhost", "wpad", "www"}

// Refusals conta os nomes que nao nasceram: Taken, porque ja sao daqui; Disputed, porque dois nos os tem;
// Bare, porque sao a propria zona do no ou estao fora da malha, e nao sobra nome nenhum para dar.
type Refusals struct{ Taken, Disputed, Bare int }

// Aliases da aos servicos escolhidos de cada tunel o nome que teriam em base
// (loja.ana.bnet.com -> loja.local.com). scope diz qual e a zona do no em cada nome. chosen sao os nomes que o dono escolheu e
// auto os que nascem sozinhos, por emparelhamento; um escolhido ganha a um automatico. Nunca sai um nome igual, acima ou abaixo de um que ja seja daqui
// (taken), nem um igual em dois nos: na duvida o nome nao existe.
func Aliases(all []Tunnel, base string, scope zones.Scope, taken []string, chosen, auto map[string][]string) (found []Tunnel, refused Refusals) {
	for _, tunnel := range all {
		if base == "" || tunnel.Via != "" {
			continue
		}
		for _, name := range tunnel.Names {
			picked := slices.Contains(chosen[tunnel.Pairing], name)
			if !picked && !slices.Contains(auto[tunnel.Pairing], name) {
				continue
			}
			sub, inside := strings.CutSuffix(name, "."+scope.NodeZone(name))
			if !inside {
				refused.Bare++
				continue
			}
			if slices.Contains(sensitive, sub) {
				continue
			}
			alias := tunnel
			alias.Domain, alias.Target, alias.Names, alias.Except = sub+"."+base, name, []string{sub + "." + base}, nil
			if clashes(alias.Domain, taken) {
				refused.Taken++
				continue
			}
			if disputed(sub, tunnel.Pairing, chosen) || !picked && disputed(sub, tunnel.Pairing, auto) {
				refused.Disputed++
				continue
			}
			found = append(found, alias)
		}
	}
	// O nome mais especifico tem de ganhar, e o nginx escolhe a primeira regex que serve.
	for i := range found {
		for _, other := range found {
			if Below(other.Domain, found[i].Domain) {
				found[i].Except = append(found[i].Except, other.Domain)
			}
		}
		slices.Sort(found[i].Except)
	}
	return found, refused
}

// Below diz se name esta estritamente abaixo de zone.
func Below(name, zone string) bool { return name != zone && zones.Under(name, zone) }

func clashes(name string, taken []string) bool {
	return slices.ContainsFunc(taken, func(other string) bool {
		other = strings.TrimPrefix(strings.ToLower(other), "*.")
		return zones.Under(name, other) || zones.Under(other, name)
	})
}

// disputed: outro emparelhamento tem o mesmo nome, um de cima ou um de baixo. Nao
// se sabe a zona de quem esta desligado, por isso compara-se o principio do nome.
func disputed(sub, pairing string, others map[string][]string) bool {
	for id, names := range others {
		if id == pairing {
			continue
		}
		for _, name := range names {
			if strings.Contains("."+name, "."+sub+".") {
				return true
			}
			for rest := sub; rest != ""; _, rest, _ = strings.Cut(rest, ".") {
				if strings.HasPrefix(name, rest+".") {
					return true
				}
			}
		}
	}
	return false
}
