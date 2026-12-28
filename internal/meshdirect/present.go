package meshdirect

import (
	"context"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
)

// Os dois agentes so se encontram depois de apresentados, e quem os apresenta e
// o gateway de um deles, ou a ligacao que os dois backends ja tenham (pairing/meet): uma ligacao curta, que os agentes nao deixam levar
// servicos. Fecha-se quando ja ha canal direto.

// introduce e a rota da apresentacao; um no antigo responde 404.
const introduce = "/services"

const (
	// wantedFor: sem ninguem a pedir servicos nao se procura o outro no.
	wantedFor = 10 * time.Minute
	// settled: o canal direto tem de durar isto para se largar o do gateway.
	settled = 10 * time.Second
	// Cada tentativa falhada dobra a espera, ate 2^maxBackoff vezes.
	presentRest = time.Minute
	maxBackoff  = 3
)

// RegisterRoutes regista o que o outro no pede: a apresentacao e o fio de bytes
// pelo gateway.
func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	s.registerSealed(mux)
	mux.HandleFunc("GET /api/mesh/pairing/{id}"+introduce, func(w http.ResponseWriter, r *http.Request) {
		p, err := s.pairings.SignedLive(r, r.PathValue("id"), nil)
		switch {
		case err != nil:
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		case !strings.EqualFold(r.Header.Get("Upgrade"), agentlink.Upgrade):
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		case !s.usable(r.Context(), p):
			http.Error(w, "este computador não aceita serviços pela internet direta", http.StatusForbidden)
			return
		}
		agent, err := agentlink.Dial(r.Context(), agentlink.Answer)
		if err != nil {
			http.Error(w, "o programa Bindnet não está aberto neste computador", http.StatusBadGateway)
			return
		}
		defer agent.Close()
		peer, err := agentlink.Switch(w)
		if err != nil {
			log.Printf("[backend] internet direta com %s: %v", p.PeerName, err)
			return
		}
		s.carry(context.Background(), p.ID, "in", agent, peer)
	})
}

func (s *Service) carry(ctx context.Context, id, way string, agent, peer io.ReadWriteCloser) {
	var upSince time.Time
	s.bridges.Carry(ctx, id+way, agent, peer, func(ctx context.Context) bool {
		if !s.up(id) {
			upSince = time.Time{}
		} else if upSince.IsZero() {
			upSince = time.Now()
		}
		p, err := s.pairings.LiveByID(ctx, id)
		return err == nil && s.usable(ctx, p) && (upSince.IsZero() || time.Since(upSince) < settled)
	})
}

type attempt struct {
	at     time.Time
	misses int
}

func (a attempt) due(now time.Time) bool {
	return a.at.IsZero() || now.Sub(a.at) >= presentRest<<min(max(a.misses-1, 0), maxBackoff)
}

// Run apresenta os agentes dos nos cujos servicos estao a ser usados. Sem
// gateway proprio, este no apresenta-se sempre: o outro nao tem como o chamar.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	tries := map[string]attempt{}
	for {
		s.look(ctx, tries)
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (s *Service) look(ctx context.Context, tries map[string]attempt) {
	if s.status() == nil {
		return
	}
	live, err := s.pairings.Live(ctx)
	if err != nil {
		return
	}
	callable := s.callable(ctx)
	for _, p := range live {
		if s.up(p.ID) {
			delete(tries, p.ID)
			continue
		}
		s.mu.Lock()
		wanted := time.Since(s.wanted[p.ID]) < wantedFor
		s.mu.Unlock()
		if p.PeerGateway == "" && !s.pairings.Linked(p.ID) || callable && !wanted || !s.usable(ctx, p) || s.bridges.Has(p.ID+"in") || s.bridges.Has(p.ID+"out") || !tries[p.ID].due(time.Now()) {
			continue
		}
		tries[p.ID] = attempt{time.Now(), tries[p.ID].misses + 1}
		go s.present(ctx, p)
	}
}

func (s *Service) present(ctx context.Context, p pairing.Pairing) {
	peer, err := s.pairings.DialPeer(ctx, p, introduce, agentlink.Upgrade)
	if err != nil {
		if status := pairing.PeerStatus(err); status != 0 && status != http.StatusNotFound {
			log.Printf("[backend] internet direta com %s: %v", p.PeerName, err)
		}
		return
	}
	keys := agentlink.KeysOf(p.SharedKey)
	agent, err := agentlink.Dial(ctx, agentlink.Call+string(keys.ID[:]))
	if err != nil {
		peer.Close()
		return
	}
	s.carry(ctx, p.ID, "out", agent, peer)
}
