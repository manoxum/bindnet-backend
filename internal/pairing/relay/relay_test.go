package relay

import (
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
)

var me, peer, owner = strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)

func TestCleanDropsLoopsAndBrokenEntries(t *testing.T) {
	long := make([]protocol.RelayService, 0, 300)
	for range 3 {
		long = append(long, protocol.RelayService{Service: "app.c.bnet.com", OwnerFingerprint: owner}) // repetidos
	}
	for _, bad := range []protocol.RelayService{
		{Service: "app.a.bnet.com", OwnerFingerprint: me},   // volta a este no
		{Service: "app.b.bnet.com", OwnerFingerprint: peer}, // seria uma oferta, nao um repasse
		{Service: "x.c.bnet.com", OwnerFingerprint: "curto"},
		{Service: "x.c.bnet.com; return 200", OwnerFingerprint: owner},
		{Service: "a\nb.c.bnet.com", OwnerFingerprint: owner},
		{Service: "*.c.bnet.com", OwnerFingerprint: owner},
		{Service: "", OwnerFingerprint: owner},
		{Service: strings.Repeat("a", 300) + ".com", OwnerFingerprint: owner},
	} {
		long = append(long, bad)
	}
	if kept := clean(long, me, peer); len(kept) != 1 || kept[0].Service != "app.c.bnet.com" {
		t.Fatalf("ficaram %+v", kept)
	}
	var many []protocol.RelayService
	for i := range 300 {
		many = append(many, protocol.RelayService{Service: "s" + strings.Repeat("x", i%50) + string(rune('a'+i%26)) + ".c.bnet.com", OwnerFingerprint: owner})
	}
	if kept := clean(many, me, peer); len(kept) > maxEntries {
		t.Fatalf("lista sem limite: %d", len(kept))
	}
	if kept := cleanTargets([]protocol.RelayTarget{{Service: "a b", Fingerprint: me}, {Service: "app.c.bnet.com", Fingerprint: "x"}}); len(kept) != 0 {
		t.Fatalf("destinos partidos: %+v", kept)
	}
}

func TestChooseIsPredictable(t *testing.T) {
	now := time.Now()
	service := protocol.RelayService{Service: "app.c.bnet.com", Owner: "C", OwnerFingerprint: owner}
	oldest := model.Pairing{ID: "1", CreatedAt: now.Add(-2 * time.Hour)}
	newest := model.Pairing{ID: "2", CreatedAt: now.Add(-time.Hour)}
	direct := model.Pairing{ID: "3", CreatedAt: now, PeerOfferEnabled: true, PeerOfferServices: []string{"app.c.bnet.com"}}
	said := map[string]Said{"1": {Services: []protocol.RelayService{service}}, "2": {Services: []protocol.RelayService{service}}}
	used := func(live []model.Pairing, failing ...string) string {
		found := ""
		for _, route := range choose(live, said, func(id string) bool { return len(failing) > 0 && failing[0] == id }) {
			if route.Unused == "" {
				if found != "" {
					t.Fatal("dois caminhos usados para o mesmo nome")
				}
				found = route.Via.ID
			}
		}
		return found
	}
	for _, live := range [][]model.Pairing{{oldest, newest}, {newest, oldest}} {
		if got := used(live); got != "1" {
			t.Errorf("ganhou %q, esperado o mais antigo", got)
		}
		if got := used(live, "1"); got != "2" {
			t.Errorf("ganhou %q com o mais antigo sem responder", got)
		}
	}
	if got := used([]model.Pairing{oldest, direct}); got != "" {
		t.Errorf("o direto tinha de ganhar, usou-se %q", got)
	}
}
