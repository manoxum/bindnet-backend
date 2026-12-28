// Package reverse guarda as ligacoes que outros nos abriram ate este por estarem atras
// de um NAT: eles chegam aqui, este no nao chega la. Ha duas, e nunca se misturam:
//
//   - o anuncio (links.go), de quem ainda nao esta emparelhado: nao prova nada, so
//     mostra o no na busca e leva o pedido de emparelhamento, que as pessoas confirmam;
//   - as ligacoes em espera (parked.go), de um emparelhamento ativo e assinado: cada
//     uma passa a ser um fio de bytes ate ao canal direto do outro no, com o TLS dos
//     dois por dentro, como numa ligacao da rede local.
//
// Quem as abre esta em behind.
package reverse

import (
	"strings"
	"sync"
	"time"
)

const (
	// domain nunca se resolve: e so um nome que cabe onde cabe um canal host:porta.
	domain = ".reverse.bindnet.internal"
	port   = "8531"
	// nameSize: um rotulo de DNS tem no maximo 63 letras, e um fingerprint pode ter mais.
	nameSize = 32
)

// Channel e o nome do canal que o no com este fingerprint abriu ate aqui.
func Channel(fingerprint string) string {
	return fingerprint[:min(len(fingerprint), nameSize)] + domain + ":" + port
}

// IsChannel diz se o canal e um destes nomes.
func IsChannel(channel string) bool { return strings.HasSuffix(channel, domain+":"+port) }

// Hub sao as ligacoes que os outros abriram ate este no. O valor vazio serve.
type Hub struct {
	mu     sync.Mutex
	links  map[string]*Link // anuncios, por nome do canal
	parked map[lane][]*Parked
	seen   map[lane]time.Time // ultima ligacao em espera de cada emparelhamento
	came   chan struct{}      // fecha-se quando chega outra
	wires  map[lane]*Wire
	rests  map[lane]time.Time // fios que falharam ha pouco
}
