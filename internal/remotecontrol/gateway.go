package remotecontrol

// O controle e o ecra externo pela internet: bytes ja cifrados entre os dois
// agentes, levados pelo gateway de um dos nos. So com o meio «gateway» aceite
// numa sessao ativa; o backend nao os consegue ler.

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

const (
	agentUpgrade = "bindnet-agent"
	// gatewayRecheck: em quanto tempo acaba uma ligacao que deixou de ser aceite.
	gatewayRecheck = 2 * time.Second
)

// agentAddress e o agente visto do contentor (o computador na ponte «proxy»).
var agentAddress = "10.91.0.1:8533"

// O agente le isto antes do aperto de mao: a ligacao veio da internet, e ele
// atende (answer) ou e ele quem fala primeiro ao no indicado (dial).
const (
	gatewayAnswer = "BNGW\x00"
	gatewayDial   = "BNGW\x01"
)

// throughGateway diz se alguma sessao ativa com o no aceita a internet aqui.
func (s *Service) throughGateway(ctx context.Context, id string) bool {
	for _, kind := range []*Service{s, s.display} {
		e, err := kind.find(ctx, id)
		if err == nil && newNode(e.pairing, e.grant, time.Now()).State == StateActive && slices.Contains(kind.accepted(e.grant.Media), media.Gateway) {
			return true
		}
	}
	return false
}

func dialAgent(ctx context.Context, preamble string) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", agentAddress)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(conn, preamble); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func registerGateway(mux *http.ServeMux, s *Service, pairings *pairing.Service) {
	mux.HandleFunc("GET /api/mesh/pairing/{id}/agent", func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedLive(r, r.PathValue("id"), nil)
		switch {
		case err != nil:
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		case !strings.EqualFold(r.Header.Get("Upgrade"), agentUpgrade):
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		case !s.throughGateway(r.Context(), p.ID):
			http.Error(w, "este computador não aceita esta sessão pela internet", http.StatusForbidden)
			return
		}
		agent, err := dialAgent(r.Context(), gatewayAnswer)
		if err != nil {
			http.Error(w, "o programa Bindnet não está aberto neste computador", http.StatusBadGateway)
			return
		}
		defer agent.Close()
		conn, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			log.Printf("[backend] sessao pelo gateway com %s: %v", p.PeerName, err)
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Time{})
		if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: "+agentUpgrade+"\r\nConnection: Upgrade\r\n\r\n"); err != nil {
			return
		}
		s.carry(context.Background(), p.ID, "in", agent, struct {
			io.Reader
			io.WriteCloser
		}{buffered.Reader, conn})
	})
}

// bridge e uma ligacao pelo gateway em curso.
type bridge struct{ close func() }

// carry copia nos dois sentidos ate um lado fechar ou o meio deixar de ser
// aceite. Uma ligacao nova do mesmo no, no mesmo sentido (way), substitui a
// anterior; com uma em cada sentido, os agentes ficam so com uma.
func (s *Service) carry(parent context.Context, id, way string, agent, peer io.ReadWriteCloser) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s.mu.Lock()
	previous, mine := s.bridges[id+way], &bridge{cancel}
	s.bridges[id+way] = mine
	s.mu.Unlock()
	if previous != nil {
		previous.close()
	}
	defer func() {
		s.mu.Lock()
		if s.bridges[id+way] == mine {
			delete(s.bridges, id+way)
		}
		s.mu.Unlock()
	}()
	go func() { _, _ = io.Copy(agent, peer); cancel() }()
	go func() { _, _ = io.Copy(peer, agent); cancel() }()
	for {
		select {
		case <-ctx.Done():
			agent.Close()
			peer.Close()
			return
		case <-time.After(gatewayRecheck):
			if !s.throughGateway(ctx, id) {
				cancel()
			}
		}
	}
}
