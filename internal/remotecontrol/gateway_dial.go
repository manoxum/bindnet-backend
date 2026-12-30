package remotecontrol

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// Cada falha seguida dobra a espera a partir de quickRetry: uma mudanca de rede resolve-se em
// segundos. Ate gatewayRest se o canal pode levar a sessao; ate introRest se so apresenta.
const (
	quickRetry  = 5 * time.Second
	gatewayRest = time.Minute
	introRest   = 5 * time.Minute
)

// Dialer abre uma ligacao de bytes ao outro no pelo gateway dele, ou pela ligacao direta.
type Dialer interface {
	DialPeer(ctx context.Context, p pairing.Pairing, suffix, name string) (io.ReadWriteCloser, error)
	Linked(id string) bool
	// Opened: o outro computador esta atras de um NAT e abriu ligacoes ate este.
	Opened(id string) bool
}

// RunGateway procura pela internet os computadores que nenhum canal
// alcanca, tambem para lhes voltar a apresentar a internet direta quando cai.
// O celular liga-se ele proprio.
func (s *Service) RunGateway(ctx context.Context, dialer Dialer, interval time.Duration) {
	pace, told := map[string]attempt{}, map[string]string{}
	for {
		s.explain(ctx, dialer, told)
		for _, c := range s.unreached(ctx, dialer, pace) {
			if due(pace, c, time.Now()) {
				go s.reach(ctx, dialer, c.pairing)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

type attempt struct {
	at     time.Time
	misses int
}

type candidate struct {
	pairing pairing.Pairing
	data    bool // o canal pelo gateway pode levar a sessao
}

// due diz se ja se pode tentar de novo, e conta a tentativa.
func due(pace map[string]attempt, c candidate, now time.Time) bool {
	last, limit := pace[c.pairing.ID], introRest
	if c.data {
		limit = gatewayRest
	}
	if now.Sub(last.at) < min(quickRetry<<min(max(last.misses-1, 0), 8), limit) {
		return false
	}
	pace[c.pairing.ID] = attempt{now, last.misses + 1}
	return true
}

// unreached lista os computadores que o gateway pode apresentar, com gateway
// conhecido e sem nenhum canal, segundo o agente. Quem ja tem um canal que nao
// e o do gateway volta a contar do zero.
func (s *Service) unreached(ctx context.Context, dialer Dialer, pace map[string]attempt) []candidate {
	var seen struct {
		Nodes map[string]struct {
			Connected bool `json:"connected"`
			Links     []struct {
				Kind string `json:"kind"`
			} `json:"links"`
		} `json:"nodes"`
	}
	if json.Unmarshal(s.Status(), &seen) != nil {
		return nil
	}
	entries, err := s.load(ctx)
	if err != nil {
		return nil
	}
	found := []candidate{}
	for _, e := range entries {
		id := e.pairing.ID
		status, known := seen.Nodes[id]
		// Ligado: quando voltar a cair, tenta-se ja e outra vez com recuo curto.
		if status.Connected {
			delete(pace, id)
		}
		for _, link := range status.Links {
			if link.Kind != media.Gateway {
				delete(pace, id)
			}
		}
		open := s.bridges.Has(id+"in") || s.bridges.Has(id+"out")
		if !known || status.Connected || open || e.pairing.Mobile || e.pairing.PeerGateway == "" && !dialer.Linked(id) && !dialer.Opened(id) {
			continue
		}
		if level := s.presentation(ctx, id); level.open {
			found = append(found, candidate{e.pairing, level.data})
		}
	}
	return found
}

func (s *Service) reach(ctx context.Context, dialer Dialer, p pairing.Pairing) {
	peer, err := dialer.DialPeer(ctx, p, "/agent", agentlink.Upgrade)
	if err != nil {
		log.Printf("[backend] sessao pelo gateway com %s: %v", p.PeerName, err)
		return
	}
	id, _ := hex.DecodeString(strings.ReplaceAll(p.ID, "-", ""))
	agent, err := agentlink.Dial(ctx, agentlink.Call+string(id))
	if err != nil {
		peer.Close()
		return
	}
	log.Printf("[backend] sessao pelo gateway com %s: ponte aberta", p.PeerName)
	s.carry(ctx, p.ID, "out", agent, peer)
	log.Printf("[backend] sessao pelo gateway com %s: ponte fechada", p.PeerName)
}

// explain regista, so quando muda, porque se tenta ou nao chegar a cada computador com sessao.
func (s *Service) explain(ctx context.Context, dialer Dialer, told map[string]string) {
	entries, err := s.load(ctx)
	if err != nil {
		return
	}
	var seen struct {
		Nodes map[string]struct {
			Connected bool `json:"connected"`
		} `json:"nodes"`
	}
	agent := json.Unmarshal(s.Status(), &seen) == nil
	for _, e := range entries {
		id := e.pairing.ID
		if e.pairing.Mobile {
			continue
		}
		level := s.presentation(ctx, id)
		if !level.open {
			why := closedToInternet(e, time.Now())
			if why != "" && told[id] != why {
				log.Printf("[backend] canal pelo gateway com %s: %s", e.pairing.PeerName, why)
			}
			told[id] = why
			continue
		}
		status, known := seen.Nodes[id]
		now := fmt.Sprintf("agente=%t conhecido=%t ligado=%t ponte=%t gateway=%t direta=%t aberta=%t dados=%t",
			agent, known, status.Connected, s.bridges.Has(id+"in") || s.bridges.Has(id+"out"),
			e.pairing.PeerGateway != "", dialer.Linked(id), dialer.Opened(id), level.data)
		if told[id] != now {
			told[id] = now
			log.Printf("[backend] canal pelo gateway com %s: %s", e.pairing.PeerName, now)
		}
	}
}

// closedToInternet diz porque e que um acordo de controle ativo nao e procurado pela internet:
// sem isto ficava «à espera do outro computador» sem uma linha no registo.
func closedToInternet(e entry, now time.Time) string {
	switch {
	case newNode(e.pairing, e.grant, now).State != StateActive:
		return ""
	case e.grant.Near:
		return "não se procura: o acordo foi aberto com o PIN e só vale de perto; para passar pela internet, pedi-lo com a senha"
	default:
		return "não se procura: as sessões ativas não aceitam a internet (ver «Meios de cada sessão»)"
	}
}
