// Package relay trata da repartilha A->B->C: um no (B) repassa a um par (A) um
// servico que outro par (C) lhe oferece e deixa repartilhar.
//
// As regras valem nos tres lados, e cada um confirma a sua parte:
//   - B so repassa o que C marcou e o que o dono de B escolheu para A;
//   - A so aceita servicos de quem nao e ele proprio nem B (sem voltas);
//   - C recusa um pedido a favor de outro se o servico ja nao estiver marcado.
//
// Ha no maximo um intermediario: o que chega repassado nunca volta a sair.
package relay

import (
	"sync"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
)

// maxEntries limita cada lista vinda de um par (a resposta do status tem 64 KB).
const maxEntries = 100

// Relay gere a repartilha deste no.
type Relay struct {
	*node.Node
	mu        sync.Mutex
	announced map[string]string
}

// clean fica so com os servicos que fazem sentido: nomes e identidades validos,
// de um dono que nao e este no (seria uma volta) nem o proprio par (nesse caso
// e uma oferta dele, nao um repasse).
func clean(services []protocol.RelayService, me, peer string) []protocol.RelayService {
	kept, seen := []protocol.RelayService{}, map[string]bool{}
	for _, item := range services {
		names, err := model.CleanServices([]string{item.Service})
		if err != nil || len(names) != 1 || seen[names[0]] || len(kept) == maxEntries {
			continue
		}
		if !protocol.FingerprintPattern.MatchString(item.OwnerFingerprint) || item.OwnerFingerprint == me || item.OwnerFingerprint == peer {
			continue
		}
		seen[names[0]] = true
		kept = append(kept, protocol.RelayService{Service: names[0], Owner: model.CleanName(item.Owner), OwnerFingerprint: item.OwnerFingerprint})
	}
	return kept
}

// cleanTargets fica com os destinos bem formados.
func cleanTargets(targets []protocol.RelayTarget) []protocol.RelayTarget {
	kept := []protocol.RelayTarget{}
	for _, item := range targets {
		names, err := model.CleanServices([]string{item.Service})
		if err != nil || len(names) != 1 || len(kept) == maxEntries || !protocol.FingerprintPattern.MatchString(item.Fingerprint) {
			continue
		}
		kept = append(kept, protocol.RelayTarget{Service: names[0], Node: model.CleanName(item.Node), Fingerprint: item.Fingerprint})
	}
	return kept
}
