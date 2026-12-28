package nat

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
)

// entrance faz do gateway publico de s: o servidor abre o TLS de fora e le o que la vai.
func entrance(t *testing.T, s *side) {
	mux := http.NewServeMux()
	s.RegisterPeerRoutes(mux)
	mux.HandleFunc("GET /api/mesh/pairing/{id}"+sealed.Suffix, func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Node.SignedLive(r, r.PathValue("id"), nil)
		if err != nil {
			s.Node.RefuseEnded(w, r, r.PathValue("id"), http.StatusUnauthorized)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		edge, err := s.Node.Tunnels.Join(r.Context(), p.ID)
		if err != nil || edge == nil {
			t.Error(err)
			return
		}
		peer, err := agentlink.SwitchTo(w, sealed.Upgrade)
		if err != nil {
			s.Node.Tunnels.Drop(edge)
			return
		}
		s.Node.Tunnels.Carry(edge, peer, func(ctx context.Context) bool { return ctx.Err() == nil })
	})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.Replace(r.URL.Path, "/_bindnet/pairing", "/api/mesh/pairing", 1)
		r.Header.Set("X-Bindnet-Channel", "gateway")
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	roots := filepath.Join(t.TempDir(), "raizes.pem")
	if err := os.WriteFile(roots, []byte(sealedtest.PEM(server.Certificate().Raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", roots)
	before := reach.Dial
	reach.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "example.com:443" {
			return nil, errors.New("ninguem em " + address)
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	// O pedido, sem chave, vai pelo transporte de todos: tambem ele nao sai daqui.
	plain := http.DefaultTransport
	inside := plain.(*http.Transport).Clone()
	inside.Proxy, inside.DialContext = nil, reach.Dial
	http.DefaultTransport = inside
	t.Cleanup(func() { reach.Dial, http.DefaultTransport = before, plain })
	for query, value := range map[string]string{`INSERT INTO mesh_gateway (id, public_url) VALUES (1, $1) ON CONFLICT (id) DO UPDATE SET public_url = $1`: "https://example.com"} {
		if _, err := s.Node.DB.Exec(query, value); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = s.Node.DB.Exec(`DELETE FROM mesh_gateway`) })
}

// Em redes diferentes, com IP publicos diferentes, e so um deles com gateway: o outro
// pede pelo https:// e tudo o resto passa pelo que ele abre.
func TestTwoNodesThatOnlyMeetOnTheInternet(t *testing.T) {
	ctx := context.Background()
	a, b := apart(t, false)
	entrance(t, a)
	id := agree(t, b, a, "https://example.com", "app.b.bnet.com", "flowcore.a.bnet.com")
	until(t, "b nao abriu ligacoes ate a", func() bool { return a.Node.Ways.Reverse.Has(id, media.Gateway) })
	if a.Node.Ways.Reverse.Has(id, media.Network) {
		t.Fatal("o que veio pelo gateway passou por rede local")
	}
	pa, pb := state(t, a, id), state(t, b, id)
	if status := ask(t, a, pa, "app.b.bnet.com"); status != http.StatusOK || b.medium != media.Gateway {
		t.Fatal("a nao usa o servico de b", status, b.medium)
	}
	if status := ask(t, a, pa, "outro.b.bnet.com"); status != http.StatusForbidden {
		t.Fatal("a usou um servico que b nao ofereceu", status)
	}
	if status := ask(t, b, pb, "flowcore.a.bnet.com"); status != http.StatusOK || a.medium != media.Gateway {
		t.Fatal("b nao usa o servico de a", status, a.medium)
	}
	a.Reconciler.SyncOnce(ctx)
	b.Reconciler.SyncOnce(ctx)
	if failed := state(t, a, id).LastError + state(t, b, id).LastError; failed != "" {
		t.Fatal(failed)
	}
	// O dono de b fecha o gateway aos servicos: por ali deixa de se chegar a eles.
	rules := media.Default()
	rules.Services = []string{media.Network}
	if err := media.Save(ctx, b.Node.DB, id, rules); err != nil {
		t.Fatal(err)
	}
	b.Node.Changed()
	until(t, "o servico continuou aberto pelo gateway", func() bool {
		request, _ := http.NewRequestWithContext(ctx, "GET", "https://x/", nil)
		response, err := a.Node.Carry(pa, "app.b.bnet.com", request)
		if err == nil {
			response.Body.Close()
		}
		return err != nil || response.StatusCode == http.StatusForbidden
	})
	if _, err := a.Actions.End(ctx, id); err != nil {
		t.Fatal(err)
	}
	until(t, "b nao soube da revogacao", func() bool { return state(t, b, id).State == "revoked_remote" })
	time.Sleep(50 * time.Millisecond)
}
