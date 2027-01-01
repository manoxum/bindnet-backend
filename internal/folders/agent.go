package folders

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"
)

const (
	// agentWait e quanto um pedido do programa espera por uma mudanca.
	agentWait = 20 * time.Second
	// agentRecheck apanha o que muda sem passar por aqui (prazos, emparelhamento).
	agentRecheck = 2 * time.Second
	// agentGone: sem noticias ha mais do que isto, o programa nao esta aberto.
	agentGone = 30 * time.Second
	// agentGap: entre dois pedidos seguidos do programa passa menos do que isto.
	agentGap = 3 * time.Second
)

// AgentFolder e uma partilha para o programa de computador. A chave so vai com
// ela ativa.
type AgentFolder struct {
	Folder
	Key string `json:"key,omitempty"`
}

// Call pede ao programa que va buscar uma ligacao do outro no.
type Call struct {
	ShareID string `json:"shareId"`
	Ticket  string `json:"ticket"`
}

// AgentView e o que o programa tem de fazer agora.
type AgentView struct {
	Tag     string        `json:"tag"`
	Folders []AgentFolder `json:"folders"`
	Calls   []Call        `json:"calls"`
	Choose  int64         `json:"choose"`
	// ChooseFor: a escolha e de onde aparece a pasta desta partilha.
	ChooseFor string `json:"chooseFor,omitempty"`
	// Drives e o que o acordo com cada no diz das pens e discos externos.
	Drives map[string]DriveTerms `json:"drives"`
}

func (s *Service) agentView(ctx context.Context) (AgentView, error) {
	view := AgentView{Folders: []AgentFolder{}, Calls: []Call{}}
	folders, pairings, err := s.All(ctx)
	if err != nil {
		return view, err
	}
	if view.Drives, err = s.driveTerms(ctx, pairings); err != nil {
		return view, err
	}
	for _, f := range folders {
		one := AgentFolder{Folder: f}
		if f.State == StateActive {
			one.Key = keyOf(pairings[f.PairingID].SharedKey, f.ID)
		}
		view.Folders = append(view.Folders, one)
	}
	for ticket, folder := range s.relay.Calls() {
		view.Calls = append(view.Calls, Call{folder, ticket})
	}
	s.mu.Lock()
	view.Choose, view.ChooseFor = s.choose, s.chooseFor
	s.mu.Unlock()
	sort.Slice(view.Calls, func(i, j int) bool { return view.Calls[i].Ticket < view.Calls[j].Ticket })
	raw, err := json.Marshal(view)
	sum := sha256.Sum256(raw)
	view.Tag = hex.EncodeToString(sum[:8])
	return view, err
}

// WaitAgent responde logo se o que ha ja nao e o que o programa tem (tag), ou
// espera por uma mudanca: revogar vale na hora.
func (s *Service) WaitAgent(ctx context.Context, tag string) (AgentView, error) {
	s.mu.Lock()
	s.polls++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.polls, s.pollAt = s.polls-1, time.Now()
		s.mu.Unlock()
	}()
	deadline := time.Now().Add(agentWait)
	for {
		s.mu.Lock()
		changed := s.changed
		s.mu.Unlock()
		view, err := s.agentView(ctx)
		if err != nil || view.Tag != tag || !time.Now().Before(deadline) {
			return view, err
		}
		select {
		case <-ctx.Done():
			return view, ctx.Err()
		case <-changed:
		case <-time.After(agentRecheck):
		}
	}
}

// present diz se ha um programa a ouvir pedidos.
func (s *Service) present() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.polls > 0 || time.Since(s.pollAt) < agentGap
}

// SetStatus guarda o que o programa ve (onde aparece cada pasta, avisos).
func (s *Service) SetStatus(status json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.seenAt = status, time.Now()
}

// Status devolve o ultimo estado do programa; nil se nao estiver aberto.
func (s *Service) Status() json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.seenAt) > agentGone {
		return nil
	}
	return s.status
}

// Choose pede ao programa que abra a escolha de uma pasta: so no computador se
// ve o disco.
func (s *Service) Choose(share string) bool {
	if !s.present() {
		return false
	}
	s.mu.Lock()
	s.choose, s.chooseFor = time.Now().UnixMilli(), share
	s.mu.Unlock()
	s.wake()
	return true
}
