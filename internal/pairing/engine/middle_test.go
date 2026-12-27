package engine

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/pairtest"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

func twoNodes(t *testing.T) (a, b *Engine, baseA, baseB string) {
	dsnA, dsnB := os.Getenv("BINDNET_TEST_DATABASE_URL_A"), os.Getenv("BINDNET_TEST_DATABASE_URL_B")
	if dsnA == "" || dsnB == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A/_B nao definidos")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	a, serverA := testNode(t, dsnA, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "flowcore.a.bnet.com")
	b, serverB := testNode(t, dsnB, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "app.b.bnet.com")
	return a, b, pairtest.Base(serverA), pairtest.Base(serverB)
}

// O intermediario troca as chaves e a CA dos dois lados e cumpre o protocolo com
// cada um. Consegue que ambos esperem confirmacao, mas os codigos sao diferentes:
// ninguem confirma e nada fica ativo.
func TestAMiddlemanCannotMatchTheCodes(t *testing.T) {
	a, b, baseA, baseB := twoNodes(t)
	middle := pairtest.NewMiddle(t)
	middle.A, middle.B = baseA, baseB
	for _, one := range []*Engine{a, b} {
		one.Node.PanelPort, one.Node.Ways.SealedPort = pairtest.Port(middle.Server), pairtest.Port(middle.Server)
	}
	ctx := context.Background()
	issued, err := a.Actions.Issue(ctx, "127.0.0.1:8531", nil, model.Terms{Consume: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Actions.Accept(ctx, issued.ID, model.Terms{OfferEnabled: true, OfferServices: []string{"app.b.bnet.com"}}); err != nil {
		t.Fatal(err)
	}
	pa, _ := store.Get(ctx, a.Node.DB, issued.ID)
	pb, _ := store.Get(ctx, b.Node.DB, issued.ID)
	if pa.State != model.StateConfirming || pb.State != model.StateConfirming || pa.Handshake.Code == "" || pb.Handshake.Code == "" {
		t.Fatalf("A=%s B=%s", pa.State, pb.State)
	}
	if pa.Handshake.Code == pb.Handshake.Code {
		t.Fatal("o intermediario conseguiu o mesmo codigo nos dois lados")
	}
	if authorizeAs(b, signing.Token(pb.ID, pb.SharedKey), "app.b.bnet.com", "10.0.0.5") {
		t.Fatal("o intermediario entrou antes da confirmacao")
	}
	// Mesmo que uma pessoa confirme sem olhar, falta a outra; passado o prazo, acaba.
	if p, err := b.Actions.Confirm(ctx, issued.ID); err != nil || p.State != model.StateConfirming {
		t.Fatalf("so um lado confirmou e ficou %s, %v", p.State, err)
	}
	late, _ := store.Get(ctx, b.Node.DB, issued.ID)
	past := time.Now().Add(-time.Second)
	late.Handshake.Until = &past
	_ = store.Save(ctx, b.Node.DB, late)
	b.Reconciler.SyncOnce(ctx)
	if p, _ := store.Get(ctx, b.Node.DB, issued.ID); p.State != model.StateCancelledLocal {
		t.Fatalf("fora do prazo ficou %s", p.State)
	}
}

// Quem responde no lugar do outro no, sem a chave, nao o termina nem lhe muda nada.
func TestUnsignedAnswersChangeNothing(t *testing.T) {
	a, _, id, _ := pairedNodes(t)
	ctx := context.Background()
	before, _ := store.Get(ctx, a.Node.DB, id)
	before.PeerCA = "" // o pior caso: a rede local em claro, sem CA para conferir
	if err := store.Save(ctx, a.Node.DB, before); err != nil {
		t.Fatal(err)
	}
	status, answer := http.StatusOK, ""
	serveOn(t, "127.0.0.7", a.Node.PanelPort, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	setChannels(t, a, id, "127.0.0.7:8531")
	const peer = `"fingerprint":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"`
	for _, one := range []struct {
		status int
		answer string
	}{
		{http.StatusNotFound, "emparelhamento desconhecido"},
		{http.StatusGone, ""},
		{http.StatusOK, `{"state":"revoked_local",` + peer + `}`},
		{http.StatusOK, `{"state":"active",` + peer + `,"gateway":"https://mau.example.com","expiresAt":"2020-01-01T00:00:00Z"}`},
		{http.StatusOK, ``},
	} {
		status, answer = one.status, one.answer
		a.Reconciler.SyncOnce(ctx)
		p, _ := store.Get(ctx, a.Node.DB, id)
		if p.State != model.StateActive || !p.PeerOfferEnabled || p.PeerGateway != before.PeerGateway || p.PeerExpiresAt != nil || p.LastError == "" {
			t.Fatalf("%d %q mudou o emparelhamento: %s, erro %q", one.status, one.answer, p.State, p.LastError)
		}
	}
}

// Com o QR nao ha codigo: o celular e o computador provam-se com o segredo.
func TestTheInviteReplacesTheCode(t *testing.T) {
	a, _, _, _ := twoNodes(t)
	catalog := []model.ResolvedName{{Name: "flowcore.a.bnet.com", Kind: model.NameExposed, TLS: true}}
	a.Node.SetCatalog(func(context.Context) ([]model.ResolvedName, error) { return catalog, nil })
	ctx, mux := context.Background(), http.NewServeMux()
	a.RegisterPeerRoutes(mux)
	invite, err := a.Phones.Invite(ctx)
	if err != nil || invite.CAKey == "" || time.Until(invite.ExpiresAt) > 10*time.Minute {
		t.Fatalf("convite: %v", err)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(invite.Secret)
	secret, phone := hex.EncodeToString(raw), pairtest.NewPhone(t, "cccccccccccccccccccccccccccccccc", model.RoleIssuer)
	stolen := phone.Request(secret)
	stolen.PublicKey = pairtest.NewPhone(t, phone.Me.Fingerprint, model.RoleIssuer).PublicKey
	if _, status, _ := a.Inbound.Request(ctx, "10.0.0.9", stolen); status != http.StatusForbidden {
		t.Fatalf("a prova passou com outra chave: %d", status)
	}
	if _, status, err := a.Inbound.Request(ctx, "10.0.0.9", phone.Request(secret)); err != nil {
		t.Fatal(status, err)
	}
	p, err := a.Actions.Accept(ctx, phone.ID, model.Terms{OfferEnabled: true, OfferServices: []string{"flowcore.a.bnet.com"}})
	if err != nil || p.State != model.StateActive || p.Handshake.Invite != "" {
		t.Fatalf("aceitar o convite = %s, %v", p.State, err)
	}
	reply, _ := a.Phones.Accepted(ctx, phone.ID)
	_, computer := agree.Parties(model.Pairing{Role: model.RoleIssuer, PeerFingerprint: reply.Accept.Fingerprint, PeerPublicKey: reply.Accept.PublicKey, PeerCA: reply.Accept.CA}, phone.Me, "")
	if !signing.Same(signing.ComputerProof(secret, phone.ID, phone.PublicKey, computer), reply.Accept.InviteProof) {
		t.Fatal("o computador nao se provou ao celular")
	}
	request := phone.Request("")
	request.ID, request.Commitment = model.NewID(), ""
	if _, status, _ := a.Inbound.Request(ctx, "10.0.0.9", request); status != http.StatusUpgradeRequired {
		t.Fatalf("um app antigo, sem compromisso = %d", status)
	}
}
