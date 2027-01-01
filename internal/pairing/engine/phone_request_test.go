package engine

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/mobile"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/pairtest"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/respond"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// O dono escolhe os servicos e pede; o celular aceita com a assinatura da
// chave partilhada. BINDNET_TEST_DATABASE_URL_A com as migracoes.
func TestComputerRequestsPhone(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	address := privateIPv4(t)
	ctx := context.Background()
	s, _ := testNode(t, dsn, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "app.a.bnet.com")
	s.Node.SetCatalog(func(context.Context) ([]model.ResolvedName, error) {
		return []model.ResolvedName{{Name: "app.a.bnet.com", Kind: model.NameExposed}, {Name: "loja.local.com", Kind: model.NameLocal}}, nil
	})
	mux := http.NewServeMux()
	s.RegisterPeerRoutes(mux)

	const phoneID = "cccccccccccccccccccccccccccccccc"
	var received protocol.RequestMessage
	listener, err := net.Listen("tcp4", net.JoinHostPort(address, "0"))
	if err != nil {
		t.Skip(err)
	}
	phone := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_bindnet/pairing/inbox" || json.NewDecoder(r.Body).Decode(&received) != nil {
			http.NotFound(w, r)
			return
		}
		respond.JSON(w, http.StatusOK, protocol.IdentityMessage{Fingerprint: phoneID, NodeName: "Pixel", Protocol: signing.ProtocolVersion})
	}))
	phone.Listener.Close()
	phone.Listener = listener
	phone.Start()
	defer phone.Close()
	_, mobile.DialPort, _ = net.SplitHostPort(listener.Addr().String())
	defer func() { mobile.DialPort = mobile.PhonePort }()

	target := net.JoinHostPort(address, mobile.DialPort)
	if _, err := s.Phones.IssueToPhone(ctx, target, "dddddddddddddddddddddddddddddddd", model.Terms{OfferAll: true}); err == nil {
		t.Fatal("aceitou outro celular no mesmo endereco")
	}
	p, err := s.Phones.IssueToPhone(ctx, target, phoneID, model.Terms{OfferAll: true})
	if err != nil || p.State != model.StatePendingOut || !p.Mobile || received.ID != p.ID || len(received.OfferServices) != 2 {
		t.Fatalf("pedido = %+v, %+v, %v", p, received, err)
	}
	if s.Reconciler.SyncOnce(ctx) {
		t.Fatal("o ciclo nao devia consultar um celular pendente")
	}

	app := pairtest.NewPhone(t, phoneID, model.RoleReceiver)
	app.ID = p.ID
	app.Learn(t, received.Fingerprint, received.PublicKey, received.CA)
	shared := app.SharedKey
	accept := func(key, nonce string) *httptest.ResponseRecorder {
		app.SharedKey = key
		defer func() { app.SharedKey = shared }()
		return app.Call(mux, "POST", "/accept", protocol.AcceptMessage{Fingerprint: phoneID, NodeName: "Pixel", PublicKey: app.PublicKey, CA: app.Me.CA, Consume: true, Channels: []string{"10.0.0.9:80"}, Nonce: nonce})
	}
	wrong := "00" + shared[2:]
	if wrong == shared { // uma em cada 256 chaves ja comeca assim
		wrong = "ff" + shared[2:]
	}
	if w := accept(wrong, app.Handshake.Nonce); w.Code != http.StatusUnauthorized {
		t.Fatalf("assinatura errada = %d", w.Code)
	}
	if w := accept(shared, ""); w.Code != http.StatusUpgradeRequired {
		t.Fatalf("app antigo, sem numero para o codigo = %d", w.Code)
	}
	w := accept(shared, app.Handshake.Nonce)
	var reveal protocol.RevealMessage
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &reveal) != nil {
		t.Fatalf("aceitar = %d", w.Code)
	}
	issuer, _ := agree.Parties(app.Pairing, app.Me, reveal.Nonce)
	if !signing.Opens(received.Commitment, p.ID, issuer) {
		t.Fatal("o computador nao mostrou o numero que prometeu")
	}
	waiting, _ := store.Get(ctx, s.Node.DB, p.ID)
	if waiting.State != model.StateConfirming || waiting.Handshake.Code != app.Code(reveal.Nonce) || authorizeWith(s, boundTo(t, app.Pairing), "loja.local.com", "10.0.0.9") {
		t.Fatalf("por confirmar = %s", waiting.State)
	}
	if _, err := s.Actions.Confirm(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if w := app.Call(mux, "POST", "/confirm", nil); w.Code != http.StatusNoContent {
		t.Fatalf("confirmar no celular = %d", w.Code)
	}
	active, err := store.Get(ctx, s.Node.DB, p.ID)
	if err != nil || active.State != model.StateActive || !active.OfferAll || !active.OfferEnabled || active.PeerOfferEnabled || len(active.Channels) != 0 {
		t.Fatalf("ativo = %+v, %v", active, err)
	}
	if !authorizeWith(s, boundTo(t, app.Pairing), "loja.local.com", "10.0.0.9") {
		t.Fatal("o celular devia usar os servicos libertados")
	}
	if _, err := s.Phones.IssueToPhone(ctx, target, phoneID, model.Terms{OfferAll: true}); err == nil {
		t.Fatal("pediu a um celular ja emparelhado")
	}
	if w := accept(shared, app.Handshake.Nonce); w.Code != http.StatusConflict {
		t.Fatalf("repetir a aceitacao = %d", w.Code)
	}
}

// confirmPhone: o celular mostra o numero dele, os dois codigos sao iguais e as
// duas pessoas confirmam.
func confirmPhone(t *testing.T, s *Engine, mux http.Handler, phone *pairtest.Phone, nonce string) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.Actions.Confirm(ctx, phone.ID); err == nil {
		t.Fatal("confirmou antes de haver codigo")
	}
	if w := phone.Call(mux, "POST", "/reveal", protocol.RevealMessage{Nonce: phone.Handshake.Nonce}); w.Code != http.StatusNoContent {
		t.Fatalf("mostrar o numero = %d %s", w.Code, w.Body)
	}
	if p, _ := store.Get(ctx, s.Node.DB, phone.ID); p.Handshake.Code == "" || p.Handshake.Code != phone.Code(nonce) {
		t.Fatal("o codigo nao e o mesmo nos dois lados")
	}
	if w := phone.Call(mux, "POST", "/confirm", nil); w.Code != http.StatusNoContent {
		t.Fatalf("confirmar no celular = %d", w.Code)
	}
	if p, err := s.Actions.Confirm(ctx, phone.ID); err != nil || p.State != model.StateActive {
		t.Fatalf("confirmar no computador = %s, %v", p.State, err)
	}
}
