package engine

import (
	"context"
	"slices"
	"testing"

	"bindnet/backend/internal/exposure/registry"
	"bindnet/backend/internal/pairing/store"
)

// Dar todos os servicos locais a um no nao os mostra aos outros, mesmo aos que tem «todos».
func TestLocalServicesOnlyForWhomReceivesThem(t *testing.T) {
	a, b, id, _ := pairedNodes(t)
	ctx := context.Background()
	if _, err := a.Node.DB.Exec(`DELETE FROM mesh_exposures;
INSERT INTO mesh_exposures (fqdn, service, source) VALUES ('loja.a.bnet.com', 'loja.local.com', 'manual'), ('admin.loja.a.bnet.com', 'admin.loja.local.com', 'local')`); err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	pb, _ := store.Get(ctx, b.Node.DB, id)
	for _, step := range []struct {
		name     string
		services []string
		all      bool
		local    *bool
		sees     bool
	}{
		{"so os expostos", nil, true, nil, false},
		{"todos os locais", nil, true, &yes, true},
		{"uma janela que nao conhece a opcao nao a tira", nil, true, nil, true},
		{"desligado", nil, true, &no, false},
		{"lista, mesmo com a loja de cima", []string{"loja.a.bnet.com"}, false, &yes, false},
		{"lista que o escolhe", []string{"admin.loja.a.bnet.com"}, false, nil, true},
	} {
		if _, err := a.Actions.UpdateOffer(ctx, id, step.services, nil, step.all, nil, nil, step.local); err != nil {
			t.Fatal(step.name, err)
		}
		a.Node.Auth.Clear()
		b.Reconciler.SyncOnce(ctx)
		got, _ := store.Get(ctx, b.Node.DB, id)
		if slices.Contains(got.PeerOfferServices, "admin.loja.a.bnet.com") != step.sees {
			t.Fatalf("%s: o outro ve %v", step.name, got.PeerOfferServices)
		}
		if authorizeWith(a, boundTo(t, pb), "admin.loja.a.bnet.com", "10.0.0.5") != step.sees {
			t.Fatalf("%s: acesso errado", step.name)
		}
		if wanted, err := registry.LocalWanted(ctx, a.Node.DB); err != nil || wanted != (step.all && step.sees) {
			t.Fatalf("%s: expor os locais = %v, %v", step.name, wanted, err)
		}
	}
	// Um acordo fora de prazo nao mantem nada exposto.
	if _, err := a.Node.DB.Exec(`UPDATE mesh_pairings SET offer_all = true, offer_local = true, peer_expires_at = now() - interval '1 minute' WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if wanted, err := registry.LocalWanted(ctx, a.Node.DB); err != nil || wanted {
		t.Fatal("expirado", wanted, err)
	}
}
