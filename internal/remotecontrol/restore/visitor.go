package restore

// No computador que quer repor: o agente diz que nos esperam pelo PIN; aqui pergunta-se a
// cada um se vale a pena pedi-lo (observe.go) e guarda-se o que o painel mostra. Nada se repoe
// sem o outro aprovar (approve.go).

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing"
)

const (
	// askAgain: chegar perto, ou definir o PIN, demora a notar-se no maximo isto.
	askAgain = 20 * time.Second
	// stale: sem noticias do agente ha mais do que isto, ja nao ha o que pedir.
	stale = 30 * time.Second
)

// Peers e o que se usa dos emparelhamentos.
type Peers interface {
	CallPeer(ctx context.Context, p pairing.Pairing, method, suffix string, body, out any) error
	Notify(title, message string, external bool)
}

// Prompt e um pedido de PIN que o painel mostra.
type Prompt struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

type waitingNode struct {
	name, state             string
	asked                   time.Time
	asking, dismissed, told bool
}

// Visitor acompanha os nos a espera. Tudo em memoria: se o backend reiniciar, volta a pedir.
type Visitor struct {
	peers   Peers
	find    func(context.Context, string) (pairing.Pairing, error)
	on      func(context.Context, string) (bool, error)
	address func(context.Context) string
	wake    func()
	now     func() time.Time
	spawn   func(func())

	mu     sync.Mutex
	seen   time.Time // ultimo estado do agente
	nodes  map[string]*waitingNode
	stamps map[string]int64
}

func NewVisitor(peers Peers, find func(context.Context, string) (pairing.Pairing, error), on func(context.Context, string) (bool, error),
	address func(context.Context) string, wake func()) *Visitor {
	return &Visitor{peers: peers, find: find, on: on, address: address, wake: wake, now: time.Now, spawn: func(work func()) { go work() },
		nodes: map[string]*waitingNode{}, stamps: map[string]int64{}}
}

// Prompts sao os pedidos que vale a pena mostrar.
func (v *Visitor) Prompts() []Prompt {
	v.mu.Lock()
	defer v.mu.Unlock()
	found := []Prompt{}
	for id, node := range v.nodes {
		if !node.dismissed && v.now().Sub(v.seen) < stale && slices.Contains([]string{stateReady, stateNoSecret, stateLocked}, node.state) {
			found = append(found, Prompt{ID: id, Name: node.name, State: node.state})
		}
	}
	slices.SortFunc(found, func(a, b Prompt) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return found
}

// Dismiss: cancelado; so volta a pedir depois de o no se voltar a ligar.
func (v *Visitor) Dismiss(id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if node := v.nodes[id]; node != nil {
		node.dismissed = true
	}
}

// Stamp vai na configuracao do agente; cresce a cada aprovacao.
func (v *Visitor) Stamp(id string) int64 {
	if v == nil {
		return 0
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.stamps[id]
}
