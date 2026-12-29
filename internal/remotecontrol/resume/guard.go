package resume

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
)

// Guard junta a escolha guardada as autorizacoes em memoria.
type Guard struct {
	db     *sql.DB
	ledger *ledger
	wake   func() // o agente recebe logo a mudanca
}

// New monta a guarda; wake acorda quem espera pelo que mudou.
func New(db *sql.DB, wake func()) *Guard { return &Guard{db: db, ledger: newLedger(), wake: wake} }

// Wire e o que o agente recebe de um no quando a regra esta ligada.
type Wire struct {
	Policy
	// AuthorizedAt: 0 = trancado; cresce a cada autorizacao.
	AuthorizedAt int64 `json:"authorizedAt"`
	// Epoch muda quando o backend arranca.
	Epoch string `json:"epoch"`
}

// Wires devolve o que juntar a cada no; com a regra desligada, nada.
func (g *Guard) Wires(ctx context.Context) (func(id string) (*Wire, error), error) {
	on, err := enabled(ctx, g.db)
	return func(id string) (*Wire, error) {
		if !on {
			return nil, nil
		}
		policy, err := load(ctx, g.db, id)
		if err != nil {
			return nil, err
		}
		since, _ := g.ledger.at(id)
		return &Wire{policy, since, g.ledger.epoch}, nil
	}, err
}

// Open diz se o no pode usar agora o que e deste computador. Se a base falhar, nao.
func (g *Guard) Open(ctx context.Context, id string) bool {
	on, err := enabled(ctx, g.db)
	if err != nil || !on {
		return err == nil
	}
	policy, err := load(ctx, g.db, id)
	since, gated := g.ledger.at(id)
	if err != nil || since == 0 || gated {
		return false
	}
	return policy.Resume(Moment{SameAsker: true, Age: max(0, time.Since(time.UnixMilli(since)))})
}

// Authorize: o dono aceitou, ou alguem entrou com o PIN ou a senha.
func (g *Guard) Authorize(id string) {
	g.ledger.authorize(id, time.Now())
	g.wake()
}

// Lock volta a perguntar a este no.
func (g *Guard) Lock(id string) {
	g.ledger.lock(id)
	g.wake()
}

// Clear tranca todos («encerrar tudo»).
func (g *Guard) Clear() {
	g.ledger.clear()
	g.wake()
}

// Observe segue o estado do agente.
func (g *Guard) Observe(status json.RawMessage) { g.ledger.observe(status) }

// near: meios que so chegam a quem esta por perto.
func near(medium string) bool {
	return slices.Contains([]string{media.Network, media.USB, media.Bluetooth}, medium)
}
