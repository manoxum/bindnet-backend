package mobilevpn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/vpn"
)

type fakeGate struct {
	running bool
	starts  int
}

func (g *fakeGate) Ensure(context.Context)       { g.starts++; g.running = true }
func (g *fakeGate) Running(context.Context) bool { return g.running }
func (g *fakeGate) Hold() func()                 { return func() {} }

func TestCountriesDoNotKeepStoppedServiceRunning(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"countries":[{"code":"PT"}]}`))
	}))
	defer server.Close()
	gate := &fakeGate{}
	s := &Service{egress: vpn.NewEgress(server.URL, "segredo").OnDemand(gate)}
	s.countries(context.Background())
	gate.running = false
	got := s.countries(context.Background())
	if gate.starts != 1 || len(got) != 1 || got[0] != "PT" {
		t.Fatalf("arranques %d, paises %v", gate.starts, got)
	}
}
