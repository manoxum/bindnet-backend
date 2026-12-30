package netmap

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
)

// fake e um no de ensaio; os pedidos vao direto ao outro fake.
type fake struct {
	name    string
	private bool
	live    []pairing.Pairing
	others  map[string]*fake
}

func (f *fake) Self(context.Context) (string, string, error)    { return "fp-" + f.name, f.name, nil }
func (f *fake) Live(context.Context) ([]pairing.Pairing, error) { return f.live, nil }
func (f *fake) Shares(context.Context) bool                     { return !f.private }
func (f *fake) Visible(_ context.Context, pr pairing.Pairing) bool {
	return !strings.HasPrefix(pr.PeerName, "oculto")
}
func (f *fake) Status() json.RawMessage {
	return json.RawMessage(`{"nodes":{"a-b":{"links":[{"kind":"usb","latencyMs":2},{"latencyMs":9}]}}}`)
}

func (f *fake) PeerRequest(ctx context.Context, pr pairing.Pairing, _, _ string, q url.Values, _ []byte, _ func() (io.Reader, int64, error)) (*http.Response, error) {
	other := f.others[pr.PeerName]
	if other == nil {
		return nil, errors.New("sem resposta")
	}
	hops, _ := strconv.Atoi(q.Get("hops"))
	at := slices.IndexFunc(other.live, func(p pairing.Pairing) bool { return p.PeerName == f.name })
	g, err := build(ctx, other, request{asker: other.live[at], hops: hops, seen: strings.Split(q.Get("seen"), ",")})
	raw, _ := json.Marshal(g)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(raw)))}, err
}

// mesh liga em cadeia A-B-C-D, com um ciclo C-A, um celular em C e um no apagado em B.
func meshOf() map[string]*fake {
	all := map[string]*fake{}
	for _, name := range []string{"a", "b", "c", "d"} {
		all[name] = &fake{name: name, others: all}
	}
	join := func(x, y string) {
		all[x].live = append(all[x].live, pairing.Pairing{ID: x + "-" + y, PeerName: y, PeerFingerprint: "fp-" + y})
		all[y].live = append(all[y].live, pairing.Pairing{ID: y + "-" + x, PeerName: x, PeerFingerprint: "fp-" + x})
	}
	join("a", "b")
	join("b", "c")
	join("c", "d")
	join("c", "a")
	all["b"].live = append(all["b"].live, pairing.Pairing{ID: "b-x", PeerName: "apagado", PeerFingerprint: "fp-x"})
	all["c"].live = append(all["c"].live,
		pairing.Pairing{ID: "c-p", PeerName: "telefone", Mobile: true},
		pairing.Pairing{ID: "c-q", PeerName: "oculto", Mobile: true})
	return all
}

func names(g Graph) []string {
	out := []string{}
	for _, n := range g.Nodes {
		out = append(out, n.Name)
	}
	slices.Sort(out)
	return out
}

func TestTheWholeMeshWithoutRepeating(t *testing.T) {
	g, err := build(context.Background(), meshOf()["a"], request{hops: maxHops - 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(g), ","); got != "a,apagado,b,c,d,telefone" {
		t.Fatalf("nos = %s", got)
	}
	if len(g.Links) != 6 {
		t.Fatalf("ligacoes = %d %+v", len(g.Links), g.Links)
	}
	first := g.Links[0]
	if first.Channel != "usb" || first.Ms == nil || *first.Ms != 2 || first.State != StateOn {
		t.Fatalf("canal = %+v", first)
	}
	off := shortID("fp-x")
	if !slices.ContainsFunc(g.Links, func(l Link) bool { return l.B == off && l.State == StateOff }) {
		t.Fatal("o no que nao responde devia ficar parado")
	}
}

func TestHopsLimitTheMap(t *testing.T) {
	all := meshOf()
	all["a"].live = all["a"].live[:1]
	g, _ := build(context.Background(), all["a"], request{hops: 1})
	if got := strings.Join(names(g), ","); got != "a,apagado,b,c" {
		t.Fatalf("nos = %s", got)
	}
}

func TestAPrivateNodeTellsNothing(t *testing.T) {
	all := meshOf()
	all["a"].live = all["a"].live[:1]
	all["b"].private = true
	g, _ := build(context.Background(), all["a"], request{hops: 3})
	if got := strings.Join(names(g), ","); got != "a,b" {
		t.Fatalf("nos = %s", got)
	}
}
