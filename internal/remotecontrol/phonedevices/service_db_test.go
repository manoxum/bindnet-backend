package phonedevices

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
)

const (
	phoneID = "11111111-2222-4333-8444-555555555555"
	grantA  = "00112233445566778899aabbccddeeff"
	grantB  = "ffeeddccbbaa99887766554433221100"
)

type fakePeers struct{ p pairing.Pairing }

func (f fakePeers) List(context.Context) ([]pairing.Public, error) {
	return []pairing.Public{f.p.Public(time.Now())}, nil
}
func (fakePeers) Notify(string, string, bool) {}

func open(t *testing.T) (*Service, pairing.Pairing) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, query := range []string{`DELETE FROM mesh_pairings`, `INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name) VALUES ('` + phoneID + `', 'issuer', 'active', 'cccccccccccccccc', 'celular')`} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	p := pairing.Pairing{ID: phoneID, State: pairing.StateActive, Mobile: true, PeerName: "celular", SharedKey: strings.Repeat("ab", 32), Role: pairing.RoleIssuer}
	return New(db, fakePeers{p}, func() {}), p
}

func cards(t *testing.T, s *Service, p pairing.Pairing) []Card {
	t.Helper()
	found, err := s.Cards(context.Background(), []pairing.Pairing{p}, map[string][]string{p.ID: {"network", "usb"}})
	if err != nil {
		t.Fatal(err)
	}
	return found[p.ID]
}

func TestAnAskWithThePasswordCarriesItsProof(t *testing.T) {
	ctx := context.Background()
	s, p := open(t)
	if _, err := s.Ask(ctx, phoneID, Camera, 60, "senha-certa-1"); err != nil {
		t.Fatal(err)
	}
	view, err := s.phoneView(ctx, phoneID)
	want, _ := proof.Of(proof.Key("senha-certa-1", phoneID), p.SharedKey, "camera:"+view.Camera.AskID)
	if err != nil || view.Camera.Proof != want || view.Microphone.Proof != "" || len(view.Camera.AskID) != 32 {
		t.Fatalf("%+v %v", view, err)
	}
	if _, err := s.Ask(ctx, phoneID, Camera, 60, ""); err != nil {
		t.Fatal(err)
	}
	if view, _ = s.phoneView(ctx, phoneID); !view.Camera.Asked || view.Camera.Proof != "" {
		t.Fatal("o pedido sem senha levou a prova do anterior")
	}
}

func TestOnlyThePhoneAllows(t *testing.T) {
	ctx := context.Background()
	s, p := open(t)
	if len(cards(t, s, p)) != 0 {
		t.Fatal("tem de nascer desligado")
	}
	if g, err := s.Ask(ctx, phoneID, Camera, 60, ""); err != nil || !g.Asked || len(cards(t, s, p)) != 0 {
		t.Fatalf("pedir não pode dar acesso: %+v %v", g, err)
	}
	if view, err := s.phoneView(ctx, phoneID); err != nil || !view.Camera.Asked || view.Camera.AskedMinutes != 60 || view.Microphone.Asked {
		t.Fatalf("%+v %v", view, err)
	}
	if err := s.receive(ctx, p, message{Action: "allow", Device: Camera, GrantID: grantA, Minutes: 60}); err != nil {
		t.Fatal(err)
	}
	// Só a câmara: o micro continua por autorizar.
	if got := cards(t, s, p); len(got) != 1 || got[0].Device != Camera || time.Until(time.Unix(got[0].ExpiresAt, 0)) < 58*time.Minute {
		t.Fatalf("%+v", got)
	}
	// Parar não retira o prazo; retirar acaba com a chave e não se reabre.
	if _, err := s.Stop(ctx, phoneID, Camera); err != nil || cards(t, s, p)[0].Stop != 1 {
		t.Fatal(err)
	}
	if _, err := s.End(ctx, phoneID, Camera); err != nil || len(cards(t, s, p)) != 0 {
		t.Fatal("retirar tem de valer já", err)
	}
	if err := s.receive(ctx, p, message{Action: "allow", Device: Camera, GrantID: grantA, Minutes: 0}); err != errGrant {
		t.Fatalf("reabriu uma autorização acabada: %v", err)
	}
}

func TestPhoneMessagesAreChecked(t *testing.T) {
	s, p := open(t)
	for _, m := range []message{
		{}, {Action: "allow", Device: "screen", GrantID: grantA}, {Action: "allow", Device: Camera, GrantID: "curto"},
		{Action: "allow", Device: Camera, GrantID: grantA, Minutes: -7}, {Action: "outra", Device: Camera, GrantID: grantA},
		{Action: "end", Device: Camera, GrantID: grantB},
	} {
		if s.receive(context.Background(), p, m) == nil {
			t.Errorf("aceitou %+v", m)
		}
	}
	if len(cards(t, s, p)) != 0 {
		t.Error("ficou algo autorizado")
	}
}

func TestDenyKeepsAnEarlierGrant(t *testing.T) {
	ctx := context.Background()
	s, p := open(t)
	_ = s.receive(ctx, p, message{Action: "allow", Device: Microphone, GrantID: grantA})
	_, _ = s.Ask(ctx, phoneID, Microphone, 0, "")
	if err := s.receive(ctx, p, message{Action: "deny", Device: Microphone}); err != nil || len(cards(t, s, p)) != 1 {
		t.Fatal(err)
	}
	if ended, err := s.EndAll(ctx); err != nil || ended != 1 || len(cards(t, s, p)) != 0 {
		t.Fatalf("encerrar tudo: %d %v", ended, err)
	}
}

func TestOnceEndsAfterUse(t *testing.T) {
	ctx := context.Background()
	s, p := open(t)
	now := time.Now()
	allow := func(id string) {
		if err := s.receive(ctx, p, message{Action: "allow", Device: Camera, GrantID: id, Minutes: onceMinutes}); err != nil {
			t.Fatal(err)
		}
	}
	allow(grantA)
	s.Observe(json.RawMessage(`{"cards":{"`+phoneID+`":{"camera":{"state":"on"}}}}`), now)
	s.settle(ctx, now)
	if s.settle(ctx, now.Add(onceGrace/2)); len(cards(t, s, p)) != 1 {
		t.Fatal("uma falha curta gastou a autorização")
	}
	if s.settle(ctx, now.Add(2*onceGrace)); len(cards(t, s, p)) != 0 {
		t.Fatal("só desta vez tem de acabar com o uso")
	}
	allow(grantB)
	if s.settle(ctx, now.Add(unusedFor+time.Minute)); len(cards(t, s, p)) != 0 {
		t.Fatal("ficou à espera sem nunca começar")
	}
}
