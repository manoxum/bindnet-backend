package meshlive

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"bindnet/backend/internal/pairing/access"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	kept, gone = "loja.eu.bnet.com", "app.eu.bnet.com"
	origin     = "cccccccccccccccccccccccccccccccc"
)

// Tudo o que tira o acesso a um servico conta para as ligacoes que ja estao abertas, e
// so para as desse servico, desse meio e desse no.
func TestWhatEndsAnOpenLink(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	run := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.Exec(statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	ctx, id := context.Background(), model.NewID()
	mode := func(value string) {
		run(`INSERT INTO dns_config (key, value) VALUES ('MESH_MODE', $1) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, value)
	}
	t.Cleanup(func() { mode("both") })
	save := func(change func(*model.Pairing)) {
		t.Helper()
		p, err := store.Get(ctx, db, id)
		if err != nil {
			t.Fatal(err)
		}
		change(&p)
		if err := store.Save(ctx, db, p); err != nil {
			t.Fatal(err)
		}
	}
	without := func(name string) media.Rules {
		rules, less := media.Default(), []string{}
		for _, medium := range rules.Services {
			if medium != name {
				less = append(less, medium)
			}
		}
		rules.Services = less
		return rules
	}
	for name, c := range map[string]struct {
		change                       func()
		lan, gateway, relayed, other bool
	}{
		"nada":                  {func() {}, true, true, true, true},
		"revogar":               {func() { save(func(p *model.Pairing) { p.State = model.StateRevokedLocal }) }, false, false, false, false},
		"apagar":                {func() { run(`DELETE FROM mesh_pairings`) }, false, false, false, false},
		"retirar da oferta":     {func() { save(func(p *model.Pairing) { p.OfferServices, p.OfferReshare = []string{kept}, nil }) }, false, false, false, true},
		"tirar da malha":        {func() { run(`DELETE FROM mesh_exposures WHERE fqdn = $1`, gone) }, false, false, false, true},
		"deixar de repartilhar": {func() { save(func(p *model.Pairing) { p.OfferReshare = nil }) }, true, true, false, true},
		"recusar a rede local":  {func() { _ = media.Save(ctx, db, id, without(media.Network)) }, false, true, false, false},
		"recusar o gateway":     {func() { _ = media.Save(ctx, db, id, without(media.Gateway)) }, true, false, true, true},
		"deixar de enviar":      {func() { mode("receive") }, false, false, false, false},
	} {
		run(`DELETE FROM mesh_pairings`)
		run(`DELETE FROM mesh_exposures`)
		run(`INSERT INTO mesh_exposures (fqdn, service) VALUES ($1, 'a.local.com'), ($2, 'b.local.com')`, kept, gone)
		run(`INSERT INTO discover_node_identity (id, fingerprint) VALUES (1, 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa') ON CONFLICT (id) DO NOTHING`)
		mode("both")
		if err := store.Save(ctx, db, model.Pairing{ID: id, Role: model.RoleReceiver, State: model.StateActive, SharedKey: "aabb", PeerFingerprint: "dddddddddddddddddddddddddddddddd",
			OfferEnabled: true, OfferServices: []string{kept, gone}, OfferReshare: []string{gone}}); err != nil {
			t.Fatal(err)
		}
		p, err := store.Get(ctx, db, id)
		if err != nil {
			t.Fatal(err)
		}
		gate := engine.New(db, "", nil).Gate
		before, err := gate.Granted(ctx, p, media.Gateway)
		if err != nil || len(before) != 2 {
			t.Fatal(name, before, err)
		}
		gate = engine.New(db, "", nil).Gate // sem o modo da malha ja lido
		c.change()
		for link, want := range map[access.Held]bool{
			{ID: id, Host: "sub." + gone, Medium: media.Network}:        c.lan,
			{ID: id, Host: gone, Medium: media.Gateway}:                 c.gateway,
			{ID: id, Host: gone, Medium: media.Network, Origin: origin}: c.relayed,
			{ID: id, Host: kept, Medium: media.Network}:                 c.other,
		} {
			if holds, err := gate.Holds(ctx, link); holds != want || err != nil {
				t.Errorf("%s: %+v continua %v, esperado %v (%v)", name, link, holds, want, err)
			}
		}
	}
}
