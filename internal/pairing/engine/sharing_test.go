package engine

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/store"
)

func setMeshMode(t *testing.T, s *Engine, mode string) {
	if _, err := s.Node.DB.Exec(`INSERT INTO dns_config (key, value) VALUES ('MESH_MODE', $1) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, mode); err != nil {
		t.Fatal(err)
	}
	s.Node.Modes = node.ModeCache{}
	s.Node.Auth.Clear()
}

// Sem envio (so a receber, ou desligada) o outro Bindnet deixa de usar os
// servicos deste e ve a oferta vazia; a oferta guardada volta ao religar.
func TestMeshModeStopsSending(t *testing.T) {
	a, b, id, _ := pairedNodes(t)
	ctx := context.Background()
	pb, _ := store.Get(ctx, b.Node.DB, id)
	token := boundTo(t, pb)
	t.Cleanup(func() { setMeshMode(t, a, "both") })

	for _, mode := range []string{"receive", "off"} {
		setMeshMode(t, a, mode)
		if authorizeWith(a, token, "flowcore.a.bnet.com", "10.0.0.5") {
			t.Fatalf("modo %s: o token do outro continua a passar", mode)
		}
		b.Reconciler.SyncOnce(ctx)
		if got, _ := store.Get(ctx, b.Node.DB, id); got.PeerOfferEnabled || len(got.PeerOfferServices) != 0 {
			t.Fatalf("modo %s: o outro ainda ve oferta %v", mode, got.PeerOfferServices)
		}
	}
	setMeshMode(t, a, "send")
	if !authorizeWith(a, token, "flowcore.a.bnet.com", "10.0.0.5") {
		t.Fatal("modo send: devia voltar a passar")
	}
	b.Reconciler.SyncOnce(ctx)
	if got, _ := store.Get(ctx, b.Node.DB, id); !got.PeerOfferEnabled || len(got.PeerOfferServices) != 1 {
		t.Fatalf("modo send: oferta nao voltou: %v", got.PeerOfferServices)
	}
}

// O dono decide por servico se o consumidor pode repartilhar: so entra o que
// esta na oferta, e o outro lado le-o pela sincronizacao assinada.
func TestOwnerDecidesReshare(t *testing.T) {
	a, b, id, _ := pairedNodes(t)
	ctx := context.Background()

	if _, err := a.Actions.UpdateOffer(ctx, id, []string{"flowcore.a.bnet.com"}, []string{"flowcore.a.bnet.com", "fora.da.oferta.com"}, false, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	pa, _ := store.Get(ctx, a.Node.DB, id)
	if strings.Join(pa.OfferReshare, ",") != "flowcore.a.bnet.com" {
		t.Fatalf("repartilha fora da oferta foi guardada: %v", pa.OfferReshare)
	}
	b.Reconciler.SyncOnce(ctx)
	pb, _ := store.Get(ctx, b.Node.DB, id)
	if !model.PeerReshares(pb, "x.flowcore.a.bnet.com") || model.PeerReshares(pb, "outro.a.bnet.com") {
		t.Fatalf("B le repartilha %v", pb.PeerOfferReshare)
	}

	if _, err := a.Actions.UpdateOffer(ctx, id, []string{"flowcore.a.bnet.com"}, nil, false, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	b.Reconciler.SyncOnce(ctx)
	if pb, _ = store.Get(ctx, b.Node.DB, id); model.PeerReshares(pb, "flowcore.a.bnet.com") {
		t.Fatal("retirar a repartilha nao chegou a B")
	}
}

// Um emparelhamento normal nunca expoe a aceitacao guardada.
func TestMobileAcceptOnlyForMobile(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	s, _ := testNode(t, dsn, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "app.a.bnet.com")
	id := model.NewID()
	if err := store.Save(context.Background(), s.Node.DB, model.Pairing{ID: id, Role: model.RoleReceiver, State: model.StateActive, PeerFingerprint: "dddddddddddddddddddddddddddddddd"}); err != nil {
		t.Fatal(err)
	}
	if _, status := s.Phones.Accepted(context.Background(), id); status != http.StatusNotFound {
		t.Fatalf("status = %d", status)
	}
}

// Partilhar tudo sem nada exposto: o que se expuser depois entra sozinho e, tirado da
// malha, sai. So vale para nomes expostos.
func TestSharingWithNothingExposedYet(t *testing.T) {
	a, b, id, _ := pairedNodes(t)
	ctx := context.Background()
	exec := func(query string) {
		if _, err := a.Node.DB.Exec(query); err != nil {
			t.Fatal(err)
		}
		a.Node.Auth.Clear()
	}
	exec(`DELETE FROM mesh_exposures`)
	if err := (&model.Terms{OfferEnabled: true}).Validate(); err == nil {
		t.Fatal("aceitou uma oferta sem servicos nem «todos»")
	}
	if p, err := a.Actions.UpdateOffer(ctx, id, nil, nil, true, nil, nil, nil); err != nil || !p.OfferEnabled || !p.OfferAll {
		t.Fatal(p, err)
	}
	pb, _ := store.Get(ctx, b.Node.DB, id)
	for _, step := range []struct {
		change string
		seen   int
	}{{`SELECT 1`, 0}, {`INSERT INTO mesh_exposures (fqdn, service) VALUES ('nova.a.bnet.com', 'svc.local.com')`, 1}, {`DELETE FROM mesh_exposures`, 0}} {
		exec(step.change)
		b.Reconciler.SyncOnce(ctx)
		got, _ := store.Get(ctx, b.Node.DB, id)
		if !got.PeerOfferEnabled || len(got.PeerOfferServices) != step.seen {
			t.Fatalf("%s: o outro ve %v", step.change, got.PeerOfferServices)
		}
		if authorizeWith(a, boundTo(t, pb), "nova.a.bnet.com", "10.0.0.5") != (step.seen == 1) || authorizeWith(a, boundTo(t, pb), "interno.a.bnet.com", "10.0.0.5") {
			t.Fatal("autorizacao errada depois de", step.change)
		}
	}
}
