package engine

import (
	"context"
	"database/sql"
	"log"
	"net/http"

	"bindnet/backend/internal/pairing/access"
	"bindnet/backend/internal/pairing/actions"
	"bindnet/backend/internal/pairing/behind"
	"bindnet/backend/internal/pairing/inbound"
	"bindnet/backend/internal/pairing/meet"
	"bindnet/backend/internal/pairing/meet/via"
	"bindnet/backend/internal/pairing/meshssh"
	"bindnet/backend/internal/pairing/mobile"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/reconcile"
	"bindnet/backend/internal/pairing/relay"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/remotecontrol/stun"
)

// Engine liga os subdominios do emparelhamento sobre o mesmo no.
type Engine struct {
	Node       *node.Node
	Actions    *actions.Actions
	Reconciler *reconcile.Reconciler
	Phones     *mobile.Phones
	Gate       *access.Gate
	Inbound    *inbound.Inbound
	Relay      *relay.Relay
	SSH        *meshssh.SSH
	Behind     *behind.Behind
	Meet       *meet.Service
	Across     *via.Via
	// Locate procura Bindnets na rede (ver SetLocator); serve para resolver um ID.
	Locate model.Locator
}

// Seen sao os Bindnets ao alcance agora: a busca na rede e os que se anunciaram.
func (e *Engine) Seen(ctx context.Context) []model.Found {
	var found []model.Found
	if e.Locate != nil {
		near, err := e.Locate(ctx)
		if err != nil {
			log.Printf("[backend] busca por ID falhou: %v", err)
		}
		found = near
	}
	for _, link := range e.Node.Ways.Reverse.Links() {
		found = append(found, model.Found{Address: reverse.Channel(link.Fingerprint), Fingerprint: link.Fingerprint})
	}
	return found
}

// New monta o emparelhamento deste no (ver node.New).
func New(db *sql.DB, caPEM string, onChange func()) *Engine {
	n := node.New(db, caPEM, onChange)
	relays := &relay.Relay{Node: n}
	n.AfterChange(func() { relays.Announce(context.Background()) })
	reconciler := &reconcile.Reconciler{Node: n, Relay: relays}
	gate := &access.Gate{Node: n, Relay: relays}
	act, back := &actions.Actions{Node: n}, &behind.Behind{Node: n, Gate: gate}
	direct := &meet.Service{Node: n, Behind: back, Issue: act.Issue, Server: func(ctx context.Context) (string, error) { return stun.Load(ctx, db) }}
	across := &via.Via{Node: n, On: direct.Helps, Own: direct.Look, Called: direct.Called}
	direct.Via = across.Ask
	direct.End = func(ctx context.Context, id string) error { _, err := act.End(ctx, id); return err }
	return &Engine{Node: n, Actions: act, Meet: direct, Across: across, Reconciler: reconciler, Phones: &mobile.Phones{Node: n, Direct: direct}, Relay: relays,
		Gate: gate, Behind: back, Inbound: &inbound.Inbound{Node: n, Sync: reconciler, Relay: relays, PhoneAsked: direct.PhoneAsked}, SSH: &meshssh.SSH{Node: n}}
}

// RegisterPeerRoutes regista a API publica entre nos.
func (e *Engine) RegisterPeerRoutes(mux *http.ServeMux) {
	inbound.RegisterPeerRoutes(mux, e.Inbound, e.Phones, e.Gate)
	if e.Behind == nil { // um motor vazio tambem regista as rotas
		e.Behind = new(behind.Behind)
	}
	e.Behind.RegisterPeerRoutes(mux)
	if e.Across == nil {
		e.Across = new(via.Via)
	}
	e.Across.RegisterPeerRoutes(mux)
}
