package remotecontrol

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"strings"
	"time"

	"bindnet/backend/internal/pairing"
)

// gatewayRest: depois de o outro no recusar, nao se insiste.
const gatewayRest = time.Minute

// Dialer abre uma ligacao de bytes ao outro no pelo gateway dele.
type Dialer interface {
	DialPeer(ctx context.Context, p pairing.Pairing, suffix, name string) (io.ReadWriteCloser, error)
}

// RunGateway procura pela internet os computadores que nenhum canal direto
// alcanca. O celular liga-se ele proprio.
func (s *Service) RunGateway(ctx context.Context, dialer Dialer, interval time.Duration) {
	rest := map[string]time.Time{}
	for {
		for _, p := range s.unreached(ctx) {
			if time.Now().Before(rest[p.ID]) {
				continue
			}
			rest[p.ID] = time.Now().Add(gatewayRest)
			go s.reach(ctx, dialer, p)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// unreached lista os computadores com uma sessao que aceita a internet, com
// gateway conhecido e sem nenhum canal, segundo o agente.
func (s *Service) unreached(ctx context.Context) []pairing.Pairing {
	var seen struct {
		Nodes map[string]agentNodeStatus `json:"nodes"`
	}
	if json.Unmarshal(s.Status(), &seen) != nil {
		return nil
	}
	entries, err := s.load(ctx)
	if err != nil {
		return nil
	}
	found := []pairing.Pairing{}
	for _, e := range entries {
		status, known := seen.Nodes[e.pairing.ID]
		s.mu.Lock()
		open := s.bridges[e.pairing.ID+"in"] != nil || s.bridges[e.pairing.ID+"out"] != nil
		s.mu.Unlock()
		if !known || status.Connected || open || e.pairing.Mobile || e.pairing.PeerGateway == "" || !s.throughGateway(ctx, e.pairing.ID) {
			continue
		}
		found = append(found, e.pairing)
	}
	return found
}

func (s *Service) reach(ctx context.Context, dialer Dialer, p pairing.Pairing) {
	peer, err := dialer.DialPeer(ctx, p, "/agent", agentUpgrade)
	if err != nil {
		if status := pairing.PeerStatus(err); status != 0 && status != 404 {
			log.Printf("[backend] sessao pelo gateway com %s: %v", p.PeerName, err)
		}
		return
	}
	id, _ := hex.DecodeString(strings.ReplaceAll(p.ID, "-", ""))
	agent, err := dialAgent(ctx, gatewayDial+string(id))
	if err != nil {
		peer.Close()
		return
	}
	s.carry(ctx, p.ID, "out", agent, peer)
}
