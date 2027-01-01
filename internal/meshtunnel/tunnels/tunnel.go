package tunnels

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"bindnet/backend/internal/meshtunnel/tunnels/neighbours"
)

// Tunnel e uma zona remota servida pelo nginx local. Names sao todos os
// nomes anunciados que o site cobre (a zona e os que estao dentro dela),
// para o certificado ter nome e *.nome de cada um: uma exposicao de zona
// do outro no (flowcore.ahmed.bnet.com) atende app.flowcore.ahmed.bnet.com,
// que *.ahmed.bnet.com nao cobre.
type Tunnel struct {
	Domain string   `json:"domain"`
	Owner  string   `json:"owner"`
	Hops   []string `json:"hops"`
	// Gateway e a entrada publica (Pangolin) do dono: o site usa-a quando
	// nenhum canal direto responde, ou sempre, quando nao ha canal direto.
	Gateway string `json:"gateway,omitempty"`
	// Direct: os dois nos aceitam os servicos pela internet direta.
	Direct bool `json:"-"`
	// Opened: chega-se ao dono pelas ligacoes que ele abre ate este no.
	Opened bool     `json:"-"`
	Names  []string `json:"names,omitempty"`
	// Pairing e o emparelhamento com o dono (ou com o par que repassa) e Token o
	// segredo com que o nginx pede ao backend que leve o pedido. So serve dentro
	// deste computador e nunca sai na API.
	Pairing string `json:"pairing,omitempty"`
	Token   string `json:"-"`
	// Via e o par que repassa o servico (repartilha); vazio = direto ao dono.
	// RelayTo e o fingerprint do dono, que o par confere antes de repassar.
	Via     string `json:"via,omitempty"`
	RelayTo string `json:"-"`
	// Target: Domain e um nome local deste computador para este servico do dono (ver Aliases).
	Target string `json:"target,omitempty"`
	// Except sao nomes abaixo de Domain servidos por outro tunel.
	Except []string `json:"-"`
	// Neighbours sao os vizinhos da rede que nao podem usar este tunel.
	Neighbours neighbours.List `json:"-"`
}

// Leads diz se ha algum caminho ate ao dono.
func (t Tunnel) Leads() bool { return len(t.Hops) > 0 || t.Direct || t.Opened || t.Gateway != "" }

type RemoteRoute struct {
	Domain   string
	Owner    string
	OwnerFP  string
	NextHop  string
	NextHops []string
	Gateway  string
	Source   string
	State    string
	// Opened: ver Tunnel.
	Opened bool
}

// CertificateDomains devolve nome e *.nome de cada nome coberto.
func CertificateDomains(tunnel Tunnel) []string {
	names := tunnel.Names
	if len(names) == 0 {
		names = []string{tunnel.Domain}
	}
	domains := make([]string, 0, 2*len(names))
	for _, name := range names {
		domains = append(domains, name, "*."+name)
	}
	return domains
}

// CertificateName identifica o certificado pelo conjunto de nomes: quando a
// cobertura muda (nova exposicao no outro no) sai um certificado novo, em
// vez de o antigo ser recusado por nao cobrir o nome novo.
func CertificateName(tunnel Tunnel) string {
	sum := sha256.Sum256([]byte(strings.Join(CertificateDomains(tunnel), ",")))
	return tunnel.Domain + "-" + hex.EncodeToString(sum[:4])
}
