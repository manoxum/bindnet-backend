// Package path regista por que caminho se encontrou um Bindnet para emparelhar, quanto demorou
// e o que mais se tentou. So tipos de caminho e tempos: nunca enderecos, nomes nem IDs, porque
// isto segue no pedido e e mostrado dos dois lados.
package path

import (
	"slices"
	"time"
)

// Caminhos.
const (
	LAN      = "lan"      // rede local
	VPN      = "vpn"      // rede privada (Tailscale e semelhantes)
	Internet = "internet" // o endereco publico de um servidor
	Gateway  = "gateway"
	Opened   = "opened" // por uma ligacao que o outro abriu ate este no (ver behind)
	Public   = "public" // a rede publica (DHT), onde so se le o endereco
	P2P      = "p2p"    // internet direta
	Mesh     = "mesh"   // atraves de outros Bindnets
)

// O que deu cada um.
const (
	Used        = "used"
	Found       = "found"  // localizou-o
	Absent      = "absent" // nao o conhece
	Silent      = "silent"
	OtherPort   = "other_port"
	OneWay      = "one_way"
	SameNetwork = "same_network"
	Refused     = "refused"
	Unreachable = "unreachable"
	Trying      = "trying"
	Pending     = "pending" // ainda sem resposta quando outro serviu
)

// longest: acima disto nenhum pedido esteve a ser feito.
const longest = int64(time.Hour / time.Millisecond)

// Try e um caminho tentado.
type Try struct {
	Kind   string `json:"kind"`
	Result string `json:"result"`
	MS     int64  `json:"ms"`
}

// Way e o resumo: o caminho usado, o tempo desde que a pessoa pediu, e tudo o que se tentou.
type Way struct {
	Used  string `json:"used,omitempty"`
	MS    int64  `json:"ms,omitempty"`
	Tries []Try  `json:"tries,omitempty"`
}

// Received junta o que o outro lado disse com used, o caminho por onde o pedido chegou mesmo
// aqui. O que vem de fora e so para mostrar: o que nao se conhece deita-se fora.
func Received(said *Way, used string) *Way {
	way := &Way{Used: used}
	if said == nil {
		return way
	}
	way.MS = min(max(said.MS, 0), longest)
	for _, one := range said.Tries {
		known := slices.ContainsFunc(way.Tries, func(other Try) bool { return other.Kind == one.Kind })
		if known || kinds[one.Kind] == "" || results[one.Result] == "" || one.Result == Used && one.Kind != used {
			continue
		}
		one.MS = min(max(one.MS, 0), longest)
		way.Tries = append(way.Tries, one)
	}
	return way
}
