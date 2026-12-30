package remotecontrol

import (
	"context"
	"errors"
)

// screenPin e o que o programa de computador le para «Projetar neste monitor»
// (BindScreen): o monitor escolhido, e um numero que so cresce para o agente
// saber que ha um pedido novo mesmo que o monitor seja o mesmo de antes.
type screenPin struct {
	Turn    int
	Monitor string
}

func (s *Service) screenPinOf(id string) screenPin {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.screenPins[id]
}

// withScreenPin preenche ScreenProject/ScreenProjectMonitor em AgentNodes; so
// existe do lado do controle (e' o node que leva o ecra, nunca o que o recebe).
func (s *Service) withScreenPin(node *AgentNode) {
	if s.kind != Control {
		return
	}
	pin := s.screenPinOf(node.ID)
	node.ScreenProject, node.ScreenProjectMonitor = pin.Turn, pin.Monitor
}

func (s *Service) bumpScreenPin(id, monitor string) {
	s.mu.Lock()
	s.screenPins[id] = screenPin{Turn: s.screenPins[id].Turn + 1, Monitor: monitor}
	s.mu.Unlock()
	s.wake()
}

// ProjectMonitor pede ao programa deste computador que mostre o ecra do no num
// dos seus proprios monitores fisicos, em ecra inteiro.
func (s *Service) ProjectMonitor(ctx context.Context, id, monitor string) (Node, error) {
	if monitor == "" {
		return Node{}, errors.New("falta escolher o monitor")
	}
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
		s.bumpScreenPin(id, monitor)
		return node.Node, nil
	}
	return Node{}, errors.New("o acordo de controle com este nó não inclui ver o ecrã")
}

// StopProjectMonitor devolve esse monitor a este computador.
func (s *Service) StopProjectMonitor(ctx context.Context, id string) (Node, error) {
	nodes, err := s.AgentNodes(ctx)
	if err != nil {
		return Node{}, err
	}
	for _, node := range nodes {
		if node.ID != id {
			continue
		}
		if s.Status() == nil {
			return Node{}, errors.New("abra o programa Bindnet neste computador e entre na sessão")
		}
		s.bumpScreenPin(id, "")
		return node.Node, nil
	}
	return Node{}, errors.New("o acordo de controle com este nó não inclui ver o ecrã")
}
