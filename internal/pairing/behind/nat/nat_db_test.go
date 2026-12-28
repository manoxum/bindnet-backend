// Package nat ensaia dois Bindnets inteiros em que um so chega ao outro num sentido.
package nat

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/sealed/sealedtest"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	front = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	back  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	// natted e o endereco do aparelho que faz o NAT, visto do no da frente.
	natted = "192.168.12.34"
)

type side struct {
	*engine.Engine
	plain, tls *httptest.Server
	routes     *http.ServeMux
	medium     string // por onde o no viu chegar o ultimo pedido a um servico
}

// newSide faz um no com o seu nginx: em claro e por TLS.
func newSide(t *testing.T, dsn, fingerprint, exposed string) *side {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, statement := range []string{`DELETE FROM mesh_pairings`, `DELETE FROM mesh_exposures`, `DELETE FROM discover_node_identity`,
		`INSERT INTO discover_node_identity (id, fingerprint) VALUES (1, '` + fingerprint + `')`,
		`INSERT INTO mesh_exposures (fqdn, service) VALUES ('` + exposed + `', 'svc.local.com')`} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	authority := sealedtest.New(t)
	s := &side{Engine: engine.New(db, authority.PEM, nil)}
	mux := http.NewServeMux()
	s.routes = mux
	s.RegisterPeerRoutes(mux)
	nginx := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, api := strings.CutPrefix(r.URL.Path, "/_bindnet/pairing")
		host, port, _ := net.SplitHostPort(r.RemoteAddr)
		if !api {
			r.Header.Set("X-Original-Host", r.Header.Get("X-Bindnet-Host"))
			r.Header.Set("X-Original-IP", host)
			r.Header.Set("X-Bindnet-TLS-Name", r.TLS.ServerName)
			held, ok := s.Gate.Admit(r.Context(), r)
			if s.medium = held.Medium; !ok {
				w.WriteHeader(http.StatusForbidden)
			}
			return
		}
		if s.Node.Tunnels.Medium(host, port) == "" {
			host = natted
		}
		r.URL.Path = "/api/mesh/pairing" + path
		r.Header.Set("X-Bindnet-Channel", "direct")
		r.Header.Set("X-Forwarded-For", host)
		r.Header.Set("X-Original-Port", port)
		mux.ServeHTTP(w, r)
	})
	s.plain, s.tls = httptest.NewServer(nginx), authority.Edge(t, false, nginx)
	t.Cleanup(func() { s.plain.CloseClientConnections(); s.plain.Close() })
	return s
}

func portOf(server *httptest.Server) string {
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	return port
}

// apart junta os dois nos com um NAT pelo meio: b chega a a, e a nunca chega a b.
// announces: b procura quem esta acima dele, como no Windows.
func apart(t *testing.T, announces bool) (a, b *side) {
	dsnA, dsnB := os.Getenv("BINDNET_TEST_DATABASE_URL_A"), os.Getenv("BINDNET_TEST_DATABASE_URL_B")
	if dsnA == "" || dsnB == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A/_B nao definidos")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	a, b = newSide(t, dsnA, front, "flowcore.a.bnet.com"), newSide(t, dsnB, back, "app.b.bnet.com")
	a.Node.PanelPort, a.Node.Ways.SealedPort = "1", "1" // nada atende
	b.Node.PanelPort, b.Node.Ways.SealedPort = portOf(a.plain), portOf(a.tls)
	a.Node.Tunnels.Edge, b.Node.Tunnels.Edge = a.tls.Listener.Addr().String(), b.tls.Listener.Addr().String()
	if announces {
		b.Behind.Upstream = func(context.Context) ([]model.Found, error) {
			return []model.Found{{Address: "127.0.0.1:8531", Fingerprint: front}}, nil
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go a.Behind.Run(ctx)
	go func() { b.Behind.Run(ctx); close(done) }()
	t.Cleanup(func() {
		stop()
		<-done
		time.Sleep(200 * time.Millisecond) // as ligacoes em espera acabam
		netaddr.IsHostOwn = netaddr.HostOwnIP
	})
	until(t, "a nao ve b", func() bool { return !announces || a.Node.Ways.Reverse.At(reverse.Channel(back)) != nil })
	return a, b
}
