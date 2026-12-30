package remotecontrol

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"bindnet/backend/internal/remotecontrol/crowd"
	"bindnet/backend/internal/remotecontrol/history"
	"bindnet/backend/internal/remotecontrol/restore"
	"bindnet/backend/internal/remotecontrol/sound"
)

func (s *Service) viewTurn(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.views[id]
}

// OpenView pede ao programa deste computador que mostre o ecra do outro no.
func (s *Service) OpenView(ctx context.Context, id string) (Node, error) {
	nodes, err := s.AgentNodes(ctx)
	if err != nil {
		return Node{}, err
	}
	for _, node := range nodes {
		if node.ID != id || node.Mode == ModeReceive || node.Mode == "" || !node.Screen {
			continue
		}
		if s.Status() == nil {
			return Node{}, errors.New("abra o programa Bindnet neste computador e entre na sessão")
		}
		s.mu.Lock()
		s.views[id]++
		s.mu.Unlock()
		s.wake()
		return node.Node, nil
	}
	return Node{}, errors.New("o acordo de controle com este nó não inclui ver o ecrã")
}

// Project pede ao programa deste computador que use o outro no como monitor.
func (s *Service) Project(ctx context.Context, id string) (Node, error) {
	node, err := s.display.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	shown := newNode(node.pairing, node.grant, time.Now())
	if shown.State != StateActive || shown.Mode == ModeReceive {
		return Node{}, errors.New("não há uma sessão de ecrã externo para projetar neste nó")
	}
	if s.Status() == nil {
		return Node{}, errors.New("abra o programa Bindnet neste computador e entre na sessão")
	}
	s.display.mu.Lock()
	s.display.views[id]++
	s.display.mu.Unlock()
	s.wake()
	return shown, nil
}

// SetStatus guarda o que o agente ve (canais, latencias, avisos) para o painel.
func (s *Service) SetStatus(status json.RawMessage) {
	now := time.Now()
	s.watchUse(status, now)
	s.restores.Observe(status)
	s.sessions.Observe(status)
	s.history.Observe(status, now)
	s.devices.Observe(status, now)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.seenAt = status, now
}

// History e o registo das sessoes; o ciclo dele grava a parte (ver RunLoop).
func (s *Service) History() *history.Ledger { return s.history }

// Status devolve o ultimo estado do agente; nil se nao estiver aberto.
func (s *Service) Status() json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status == nil || time.Since(s.seenAt) > agentGone {
		return nil
	}
	return s.status
}

// phoneViewOf mostra o acordo do lado do celular.
func phoneViewOf(e entry) phoneView {
	node := newNode(e.pairing, e.grant, time.Now())
	view := phoneView{State: node.State, GrantID: node.Grant.ID, Terms: node.Terms.reversed(), Media: node.Media, Near: node.Near}
	switch node.State {
	case StatePendingIn:
		view.State = StatePendingOut
	case StatePendingOut:
		view.State = StatePendingIn
	}
	if node.ExpiresAt != nil {
		view.ExpiresAt = node.ExpiresAt.Unix()
	}
	return view
}

// overview junta tudo o que o painel mostra sobre o controle remoto.
func (s *Service) overview(ctx context.Context) (map[string]any, error) {
	nodes, err := s.Nodes(ctx)
	screens, screensErr := s.HomeScreens(ctx)
	group, soundErr := sound.Load(ctx, s.db)
	most, limitErr := crowd.Limit(ctx, s.db)
	again, againErr := restore.Enabled(ctx, s.db)
	return map[string]any{"nodes": nodes, "agent": s.Status(), "screens": screens, "sound": group, "maxGuests": most, "restore": again}, errors.Join(err, screensErr, soundErr, limitErr, againErr)
}

// follow segue um acordo que mudou. So se chega a ativo com o dono a aceitar, a pedir,
// ou com o PIN ou a senha: conta como autorizacao. Fora de ativo, o historico fecha.
func (s *Service) follow(id, state string) {
	if state == StateActive {
		s.sessions.Authorize(id)
		s.history.Renew(id, s.kind.peer)
	} else {
		s.history.End(id, s.kind.peer, time.Now())
	}
}
