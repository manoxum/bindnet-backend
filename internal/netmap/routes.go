package netmap

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/files/peers"
	"bindnet/backend/internal/files/peers/mesh"
	"bindnet/backend/internal/files/reply"
	"bindnet/backend/internal/pairing"
)

// keep e por quanto tempo uma resposta serve outra vez: ha varias janelas a
// perguntar e cada pergunta atravessa a malha.
const keep = 10 * time.Second

type node struct {
	*peers.Peers
	db       *sql.DB
	pairings *pairing.Service
	status   func() json.RawMessage
}

func (n node) Self(ctx context.Context) (string, string, error) {
	var fingerprint string
	err := n.db.QueryRowContext(ctx, `SELECT fingerprint FROM discover_node_identity WHERE id = 1`).Scan(&fingerprint)
	if err != nil {
		return "", "", err
	}
	settings, err := dns.HostDNSConfig(ctx, n.db)
	name := strings.TrimSpace(settings[dns.KeyNodeName])
	if name == "" {
		name, _ = os.Hostname()
	}
	return fingerprint, name, err
}

func (n node) Live(ctx context.Context) ([]pairing.Pairing, error) { return n.pairings.Live(ctx) }

func (n node) Shares(ctx context.Context) bool {
	send, _ := n.pairings.Directions(ctx)
	return send
}

func (n node) Visible(ctx context.Context, pr pairing.Pairing) bool { return n.Reachable(ctx, pr) }

func (n node) Status() json.RawMessage { return n.status() }

type cache struct {
	mu   sync.Mutex
	seen map[string]cached
}

type cached struct {
	at    time.Time
	graph Graph
}

func (c *cache) get(ctx context.Context, from source, ask request) (Graph, error) {
	key := ask.asker.ID + "|" + strconv.Itoa(ask.hops) + "|" + strings.Join(ask.seen, ",")
	c.mu.Lock()
	entry, ok := c.seen[key]
	c.mu.Unlock()
	if ok && time.Since(entry.at) < keep {
		return entry.graph, nil
	}
	graph, err := build(ctx, from, ask)
	if err != nil {
		return graph, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen == nil || len(c.seen) > 64 {
		c.seen = map[string]cached{}
	}
	c.seen[key] = cached{time.Now(), graph}
	return graph, nil
}

// RegisterRoutes expoe o mapa completo ao painel (com sessao) e aos
// emparelhados (pedido assinado): outro computador, ou um celular com acesso
// a malha.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, p *peers.Peers, db *sql.DB, pairings *pairing.Service, status func() json.RawMessage) {
	from, kept := node{p, db, pairings, status}, &cache{}
	mux.HandleFunc("GET /api/mesh/map", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		graph, err := kept.get(r.Context(), from, request{hops: maxHops - 1})
		reply.JSON(w, graph, err)
	}))
	mux.HandleFunc("GET /api/mesh/pairing/{id}/map", func(w http.ResponseWriter, r *http.Request) {
		pr, ok := p.PeerAuth(w, r)
		if !ok || !p.VerifyEmpty(w, r, pr) {
			return
		}
		ask := request{asker: pr, hops: maxHops - 1}
		if pr.Mobile {
			if !mesh.UsesMesh(pr) {
				http.Error(w, "este celular não tem acesso à malha", http.StatusForbidden)
				return
			}
		} else {
			asked, _ := strconv.Atoi(r.URL.Query().Get("hops"))
			ask.hops = min(max(asked, 0), maxHops-1)
			if list := r.URL.Query().Get("seen"); list != "" && len(list) < 2048 {
				ask.seen = strings.Split(list, ",")
			}
		}
		graph, err := kept.get(r.Context(), from, ask)
		reply.JSON(w, graph, err)
	})
}
