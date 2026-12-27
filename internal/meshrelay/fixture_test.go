package meshrelay

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/access"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/store"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	fpA     = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	fpB     = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	fpC     = "cccccccccccccccccccccccccccccccc"
	service = "app.c.bnet.com"
)

// testNode e um Bindnet inteiro em processo, com base, CA e IP proprios. Faz de
// nginx: o canal direto com TLS da sua CA, e a API em claro ate os dois se conhecerem.
type testNode struct {
	*engine.Engine
	ip     string
	relay  *Relay
	ca     *sealedtest.Authority
	origin http.HandlerFunc
	// old: um Bindnet sem repartilha (nao a diz no status nem a atende).
	old bool
}

// gate da ao repasse a parte dos emparelhamentos que ele usa.
type gate struct{ *access.Gate }

func (g gate) RenewRelay(ctx context.Context, grant pairing.RelayGrant) (pairing.RelayGrant, error) {
	return g.Renew(ctx, grant)
}

func newNode(t *testing.T, env, ip, fingerprint, exposed string) *testNode {
	t.Helper()
	dsn := os.Getenv(env)
	if dsn == "" {
		t.Skip(env + " nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, statement := range []string{`DELETE FROM mesh_pairings`, `DELETE FROM mesh_exposures`, `DELETE FROM discover_node_identity`} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO discover_node_identity (id, fingerprint) VALUES (1, $1)`, fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO mesh_exposures (fqdn, service) VALUES ($1, 'svc.local.com')`, exposed); err != nil {
		t.Fatal(err)
	}
	n := &testNode{ip: ip, ca: sealedtest.New(t)}
	n.Engine = engine.New(db, n.ca.PEM, nil)
	n.relay = New(gate{n.Gate})
	n.Node.AfterChange(func() { n.relay.Recheck(context.Background()) })
	return n
}

// pair emparelha dois nos; cada um oferece ao outro o que se lhe disser.
func pair(t *testing.T, x, y *testNode, xOffers, yOffers []string) string {
	t.Helper()
	ctx := context.Background()
	issued, err := x.Actions.Issue(ctx, y.ip+":8531", nil, model.Terms{OfferEnabled: len(xOffers) > 0, OfferServices: xOffers, Consume: true})
	if err != nil {
		t.Fatal(err)
	}
	y.channels(t, issued.ID, x.ip+":8531") // o pedido chega de 127.0.0.1, comum a todos
	if _, err := y.Actions.Accept(ctx, issued.ID, model.Terms{OfferEnabled: len(yOffers) > 0, OfferServices: yOffers, Consume: true}); err != nil {
		t.Fatal(err)
	}
	for _, one := range []*testNode{x, y} { // as duas pessoas confirmam o codigo
		if _, err := one.Actions.Confirm(ctx, issued.ID); err != nil {
			t.Fatal(err)
		}
	}
	x.channels(t, issued.ID, y.ip+":443")
	return issued.ID
}

func (n *testNode) channels(t *testing.T, id string, channels ...string) {
	t.Helper()
	p, err := store.Get(context.Background(), n.Node.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	p.Channels = channels
	if err := store.Save(context.Background(), n.Node.DB, p); err != nil {
		t.Fatal(err)
	}
}
