package pairtest_test

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/pairtest"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/store"
)

// secure e a porta TLS de cada no, pela porta em claro.
var secure = map[*httptest.Server]*httptest.Server{}

// facing diz a s onde esta o outro no.
func facing(s *engine.Engine, other *httptest.Server) {
	s.Node.PanelPort = pairtest.Port(other)
	_, s.Node.Ways.SealedPort, _ = net.SplitHostPort(secure[other].Listener.Addr().String())
}

// fakeNodeServer e um no sem PostgreSQL; answered junta o que a caixa de
// entrada respondeu.
func fakeNodeServer(t *testing.T, dsn string, answered *strings.Builder) (*engine.Engine, *httptest.Server) {
	db, err := sql.Open("pairingfake", t.Name()+"#"+dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	authority := sealedtest.New(t)
	s := engine.New(db, authority.PEM, nil)
	mux := http.NewServeMux()
	s.RegisterPeerRoutes(mux)
	api := http.StripPrefix("/_bindnet/pairing", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api/mesh/pairing" + r.URL.Path
		if r.URL.Path != "/api/mesh/pairing/inbox" {
			mux.ServeHTTP(w, r)
			return
		}
		kept := httptest.NewRecorder()
		mux.ServeHTTP(kept, r)
		answered.Write(kept.Body.Bytes())
		w.WriteHeader(kept.Code)
		_, _ = w.Write(kept.Body.Bytes())
	}))
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	secure[server] = authority.Edge(t, false, api)
	return s, server
}

// Quem recebe o pedido com a localizacao desligada nao diz o nome: quem pede
// ve o endereco ate a aceitacao, que ja traz o nome.
func TestHiddenNodeGivesItsNameOnlyOnAcceptance(t *testing.T) {
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	for _, c := range []struct {
		title, visible, pending string
		oldIssuer               bool
	}{
		{"visivel", "true", "no-b", false},
		{"escondido", "false", "127.0.0.1", false},
		// Um no anterior guarda o nome vazio que recebeu e conclui na mesma.
		{"escondido, quem pede e antigo", "false", "127.0.0.1", true},
	} {
		t.Run(c.title, func(t *testing.T) {
			var answered, ignored strings.Builder
			a, serverA := fakeNodeServer(t, "no-a|true", &ignored)
			b, serverB := fakeNodeServer(t, "no-b|"+c.visible, &answered)
			facing(a, serverB)
			facing(b, serverA)
			ctx := context.Background()
			issued, err := a.Actions.Issue(ctx, "127.0.0.1:8531", nil, model.Terms{OfferEnabled: true, OfferAll: true})
			if err != nil {
				t.Fatal(err)
			}
			if named := strings.Contains(answered.String(), "no-b"); named != (c.visible == "true") {
				t.Errorf("resposta ao pedido: %s", answered.String())
			}
			if issued.PeerName != c.pending {
				t.Errorf("antes da aceitacao mostra %q, esperava %q", issued.PeerName, c.pending)
			}
			if c.oldIssuer {
				issued.PeerName = ""
				if err := store.Save(ctx, a.Node.DB, issued); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := b.Actions.Accept(ctx, issued.ID, model.Terms{Consume: true}); err != nil {
				t.Fatal(err)
			}
			accepted, err := store.Get(ctx, a.Node.DB, issued.ID)
			if err != nil || accepted.PeerName != "no-b" {
				t.Fatalf("depois da aceitacao: %q %v", accepted.PeerName, err)
			}
			both := []*engine.Engine{a, b}
			codes := map[string]bool{}
			for _, one := range both {
				p, err := store.Get(ctx, one.Node.DB, issued.ID)
				if err != nil || p.State != model.StateConfirming || p.Handshake.Code == "" {
					t.Fatalf("antes de confirmar: %s %v", p.State, err)
				}
				codes[p.Handshake.Code] = true
			}
			if len(codes) != 1 {
				t.Fatalf("codigos diferentes: %v", codes)
			}
			for _, one := range both {
				if _, err := one.Actions.Confirm(ctx, issued.ID); err != nil {
					t.Fatal(err)
				}
			}
			for _, one := range both {
				p, err := store.Get(ctx, one.Node.DB, issued.ID)
				if err != nil || p.State != model.StateActive {
					t.Fatalf("estado %s %v", p.State, err)
				}
			}
		})
	}
}
