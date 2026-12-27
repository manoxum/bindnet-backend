package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/agentlink/agenttest"
	"bindnet/backend/internal/folders"
	"bindnet/backend/internal/meshdirect"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/ways"
)

func run(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// side e um no: a sua base, os seus emparelhamentos e as suas pastas.
type side struct {
	db       *sql.DB
	pairings *pairing.Service
	direct   *meshdirect.Service
	folders  *folders.Service
	web      *httptest.Server
}

// rig sao dois nos: A tem a pasta, B usa-a. O nginx de A sao tres servidores que
// dizem por onde o pedido entrou, como os sites gerados; last e o ultimo usado.
type rig struct {
	a, b  *side
	up    atomic.Bool
	last  atomic.Value
	agent *agenttest.Agent
	plain *httptest.Server // o canal direto sem TLS, por onde o agente entrega
}

func (r *rig) online(on bool) { r.up.Store(on) }

// accept muda os meios que um lado aceita e diz-lo ao outro.
func (r *rig) accept(t *testing.T, one *side, rules media.Rules) {
	t.Helper()
	other := map[bool]*side{true: r.b, false: r.a}[one == r.a]
	if err := media.Save(context.Background(), one.db, pairID, rules); err != nil {
		t.Fatal(err)
	}
	if _, err := media.SavePeerServices(context.Background(), other.db, pairID, rules.Services); err != nil {
		t.Fatal(err)
	}
	r.a.direct.Forget()
	r.b.direct.Forget()
}

// entrance e o nginx de A numa das entradas.
func (r *rig) entrance(name, channel, source string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.last.Store(name)
		q.URL.Path = strings.Replace(q.URL.Path, "/_bindnet/pairing/", "/api/mesh/pairing/", 1)
		q.Header.Set("X-Bindnet-Channel", channel)
		from := source
		if from == "" { // o nginx ve o fio chegar do endereco e da porta deste backend
			from, _, _ = net.SplitHostPort(q.RemoteAddr)
		}
		q.Header.Set("X-Forwarded-For", from)
		r.a.web.Config.Handler.ServeHTTP(w, q)
	})
}

func newRig(t *testing.T) *rig {
	r, ctx, authority := &rig{}, t.Context(), sealedtest.New(t)
	roles := map[**side]string{&r.a: "issuer", &r.b: "receiver"} // a assinatura de um nao serve ao outro
	for name, one := range map[string]**side{"BINDNET_TEST_DATABASE_URL_A": &r.a, "BINDNET_TEST_DATABASE_URL_B": &r.b} {
		if os.Getenv(name) == "" {
			t.Skip(name + " nao definido")
		}
		db, err := sql.Open("pgx", os.Getenv(name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		run(t, db, `DELETE FROM mesh_pairings`)
		run(t, db, `INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name, shared_key, peer_ca) VALUES ($1::uuid, $4, 'active', 'cccccccccccccccc', 'outro', $2, $3)`, pairID, sharedKey, authority.PEM, roles[one])
		s := &side{db: db, pairings: pairing.NewService(db, "", nil)}
		s.folders = folders.NewService(db, s.pairings)
		s.direct = meshdirect.New(s.pairings, func() json.RawMessage { return status(r.up.Load()) }, func(context.Context) bool { return true })
		s.pairings.SetDirect(s.direct)
		mux := http.NewServeMux()
		registerPeer(mux, s.folders, s.pairings)
		s.direct.RegisterRoutes(mux)
		s.web = httptest.NewServer(mux)
		t.Cleanup(s.web.Close)
		*one = s
	}
	r.accept(t, r.a, media.Default())
	r.accept(t, r.b, media.Default())

	lan := authority.Edge(t, false, r.entrance("direct", "direct", "192.0.2.9"))
	front := authority.Edge(t, false, r.entrance("p2p", "direct", "10.91.0.1"))
	// O gateway abre um fio de bytes, e por dentro dele chega-se ao canal direto.
	inner := authority.Edge(t, false, r.entrance("gateway", "direct", ""))
	r.plain = httptest.NewServer(r.entrance("agente", "direct", "10.91.0.1"))
	gateway := httptest.NewTLSServer(r.entrance("servidor do gateway", "gateway", "10.91.0.1"))
	// O gateway confere-se pelas autoridades do sistema: aqui, a do servidor de teste.
	roots := filepath.Join(t.TempDir(), "raizes.pem")
	if err := os.WriteFile(roots, []byte(sealedtest.PEM(gateway.Certificate().Raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", roots)

	r.agent = agenttest.Start(t, entrance, func() (net.Conn, error) { return net.Dial("tcp", front.Listener.Addr().String()) })
	r.agent.Serving.Store(true)
	address, dial, edge := agentlink.Address, reach.Dial, ways.Edge
	agentlink.Address, ways.Edge = r.agent.Address, inner.Listener.Addr().String()
	netaddr.IsHostOwn = func(ip net.IP) bool { return ip.String() == "10.91.0.1" }
	reach.Dial = func(ctx context.Context, network, to string) (net.Conn, error) {
		for host, server := range map[string]*httptest.Server{"192.0.2.7:443": lan, "example.com:443": gateway} {
			if to == host {
				return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
			}
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	t.Cleanup(func() {
		agentlink.Address, reach.Dial, ways.Edge, netaddr.IsHostOwn = address, dial, edge, netaddr.HostOwnIP
		for _, server := range []*httptest.Server{r.plain, gateway} {
			server.CloseClientConnections()
			server.Close()
		}
	})
	go r.a.program(ctx, t)
	go r.a.folders.RunLoop(ctx, time.Minute)
	time.Sleep(100 * time.Millisecond)
	return r
}
