package remotecontrol

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/remotecontrol/history"
	"bindnet/backend/internal/remotecontrol/phonedevices"
	"bindnet/backend/internal/remotecontrol/restore"
	"bindnet/backend/internal/remotecontrol/resume"
	"bindnet/backend/internal/remotecontrol/stun"
	"bindnet/backend/internal/remotecontrol/users"
)

// Peers e o que se usa dos emparelhamentos.
type Peers interface {
	List(ctx context.Context) ([]pairing.Public, error)
	CallPeer(ctx context.Context, p pairing.Pairing, method, suffix string, body, out any) error
	Notify(title, message string, external bool)
}

// Service junta os acordos de controle aos emparelhamentos.
type Service struct {
	kind Kind
	// display sao os acordos de ecra externo, que o agente recebe com os de
	// controle; onWake avisa quem os junta.
	display *Service
	// twin e o outro tipo de sessao com o mesmo no (ver together.go).
	twin   *Service
	onWake func()
	// history regista as sessoes dos dois tipos.
	history *history.Ledger
	// devices sao a camara e o micro dos celulares neste computador.
	devices *phonedevices.Service
	// restores sao os nos a espera do PIN para repor; public, o IP publico daqui.
	restores *restore.Visitor
	public   *restore.PublicIP
	// sessions diz quem retoma sem perguntar (pacote resume); e a mesma nos dois tipos.
	sessions *resume.Guard

	db    *sql.DB
	peers Peers
	// users sao os utilizadores remotos; a mesma lista nos dois tipos de sessao.
	users *users.Store

	// guard conta uma senha errada de cada vez; e o mesmo nos dois tipos de sessao.
	guard *sync.Mutex
	// saving protege ler-decidir-gravar; nunca se fala com o outro no com ele.
	saving sync.Mutex

	mu      sync.Mutex
	changed chan struct{} // fecha-se a cada mudanca
	views   map[string]int
	// screenPins: «Projetar neste monitor» (BindScreen), só do lado do controle.
	screenPins map[string]screenPin
	uses       map[string]use // so para os acordos de uma sessao
	proofs     map[string]offered
	debugs     debugAsks
	status     json.RawMessage
	seenAt     time.Time
	bridges    agentlink.Bridges // ligacoes pelo gateway abertas agora
}

func newKind(kind Kind, db *sql.DB, peers Peers) *Service {
	return &Service{kind: kind, db: db, peers: peers, users: users.New(db), changed: make(chan struct{}), views: map[string]int{}, screenPins: map[string]screenPin{}, uses: map[string]use{},
		guard: &sync.Mutex{}, proofs: map[string]offered{}}
}

// NewService monta o controle remoto, com o ecra externo por dentro.
func NewService(db *sql.DB, peers Peers) *Service {
	control := newKind(Control, db, peers)
	control.display = newKind(Display, db, peers)
	control.twin, control.display.twin = control.display, control
	control.display.onWake, control.display.guard = control.wake, control.guard
	control.sessions = resume.New(db, control.wake)
	control.display.sessions = control.sessions
	control.history = history.New(db)
	control.display.history = control.history
	control.devices = phonedevices.New(db, peers, control.wake)
	control.public = &restore.PublicIP{Server: func(ctx context.Context) (string, error) { return stun.Load(ctx, db) }}
	control.display.public = control.public
	control.restores = restore.NewVisitor(peers, func(ctx context.Context, id string) (pairing.Pairing, error) {
		e, err := control.find(ctx, id)
		return e.pairing, err
	}, func(ctx context.Context, id string) (bool, error) { return restore.On(ctx, db, id) }, control.public.Address, control.wake)
	return control
}

// Displays sao as sessoes de ecra externo.
func (s *Service) Displays() *Service { return s.display }

type entry struct {
	pairing pairing.Pairing
	grant   Grant
}

// accepted sao os meios desta sessao.
func (s *Service) accepted(rules media.Rules) []string {
	if s.kind == Display {
		return rules.Display
	}
	return rules.Control
}

func (s *Service) load(ctx context.Context) ([]entry, error) {
	pairings, err := s.peers.List(ctx)
	if err != nil {
		return nil, err
	}
	grants, err := loadAll(ctx, s.db, s.kind.table)
	if err != nil {
		return nil, err
	}
	chosen, err := media.All(ctx, s.db)
	if err != nil {
		return nil, err
	}
	entries := make([]entry, 0, len(pairings))
	for _, view := range pairings {
		grant, found := grants[view.ID]
		if !found {
			grant = newGrant()
		}
		rules, found := chosen[view.ID]
		if !found {
			rules = media.Default()
		}
		grant.Media = rules
		entries = append(entries, entry{view.Pairing, grant})
	}
	return entries, nil
}

func (s *Service) find(ctx context.Context, id string) (entry, error) {
	entries, err := s.load(ctx)
	if err != nil {
		return entry{}, err
	}
	for _, e := range entries {
		if e.pairing.ID == id {
			return e, nil
		}
	}
	return entry{}, pairing.ErrNotFound
}

// errChanged: o acordo mudou enquanto se falava com o outro no.
var errChanged = errors.New("o emparelhamento de controle mudou entretanto; tente de novo")

// update rele o acordo, aplica change e grava. change devolve um erro para
// desistir.
func (s *Service) update(ctx context.Context, id string, change func(p pairing.Pairing, g *Grant) error) (Node, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	e, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	before := e.grant
	if err := change(e.pairing, &e.grant); err != nil {
		return Node{}, err
	}
	if err := save(ctx, s.db, s.kind.table, id, e.grant); err != nil {
		return Node{}, err
	}
	if before.ID != e.grant.ID || before.State != e.grant.State {
		reportAgreement(s.kind, id, before, e.grant)
		s.forgetUse(id)
		s.follow(id, e.grant.State)
	}
	if before.ID != e.grant.ID || e.grant.State != StateActive {
		if err := s.drop(ctx, id); err != nil {
			return Node{}, err
		}
	}
	s.wake()
	return newNode(e.pairing, e.grant, time.Now()), nil
}

// Nodes lista os nos com emparelhamento ativo.
func (s *Service) Nodes(ctx context.Context) ([]Node, error) {
	entries, err := s.load(ctx)
	nodes := []Node{}
	if err != nil {
		return nodes, err
	}
	secrets := map[string]nodePassword{}
	if s.kind == Control {
		secrets, err = s.passwords(ctx)
	}
	for now, i := time.Now(), 0; i < len(entries); i++ {
		if entries[i].pairing.Live(now) {
			node := newNode(entries[i].pairing, entries[i].grant, now)
			secret, found := secrets[node.ID]
			node.Password, node.PasswordScreen, node.PasswordPIN, node.PasswordID, node.LockedUntil = found, secret.screen, secret.pin, secret.id, secret.locked
			if node.State == StateActive {
				found, err := s.proposals(ctx, node.ID)
				if err != nil {
					return nodes, err
				}
				node.Sent, node.Received = found.Sent, found.Received
			}
			nodes = append(nodes, node)
		}
	}
	fill(pointers(nodes, func(n *Node) *Node { return n }))
	return nodes, err
}
