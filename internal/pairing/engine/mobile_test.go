package engine

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/mobile"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/pairtest"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// Um celular (sem canais nem servidor) pede, le a aceitacao, assina o status,
// usa o token e ve a revogacao. BINDNET_TEST_DATABASE_URL_A com as migracoes.
func TestMobilePairingEndToEnd(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	defer func() { netaddr.IsHostOwn = netaddr.HostOwnIP }()
	ctx := context.Background()
	s, _ := testNode(t, dsn, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "app.a.bnet.com")
	catalog := []model.ResolvedName{{Name: "app.a.bnet.com", Kind: model.NameExposed, TLS: true}, {Name: "loja.local.com", Kind: model.NameLocal, TLS: true}}
	s.Node.SetCatalog(func(context.Context) ([]model.ResolvedName, error) { return catalog, nil })
	mux := http.NewServeMux()
	s.RegisterPeerRoutes(mux)

	phone := pairtest.NewPhone(t, "cccccccccccccccccccccccccccccccc", model.RoleIssuer)
	id, request := phone.ID, phone.Request("")
	request.OfferEnabled, request.OfferServices, request.Channels = true, []string{"nao.serve.bnet.com"}, []string{"10.0.0.9:80"}
	if _, status, err := s.Inbound.Request(ctx, "10.0.0.9", request); err != nil {
		t.Fatal(status, err)
	}
	p, err := store.Get(ctx, s.Node.DB, id)
	if err != nil || !p.Mobile || len(p.Channels) != 0 || p.PeerOfferEnabled || !p.OfferEnabled {
		t.Fatalf("pedido do celular = %+v, %v", p, err)
	}

	call := func(suffix string) (*httptest.ResponseRecorder, []byte) {
		w := phone.Call(mux, "GET", suffix, nil)
		return w, w.Body.Bytes()
	}
	readAccept := func() mobile.AcceptReply {
		w, body := call("/accept")
		var reply mobile.AcceptReply
		if w.Code != http.StatusOK || json.Unmarshal(body, &reply) != nil {
			t.Fatalf("accept = %d %s", w.Code, body)
		}
		return reply
	}
	if reply := readAccept(); reply.State != model.StatePendingIn || reply.Accept != nil {
		t.Fatalf("antes de aceitar = %+v", reply)
	}
	if _, err := s.Actions.Accept(ctx, id, model.Terms{OfferEnabled: true, OfferServices: []string{"app.a.bnet.com"}}); err != nil {
		t.Fatal(err)
	}
	reply := readAccept()
	if reply.State != model.StateConfirming || reply.Accept == nil || strings.Join(reply.Accept.OfferServices, ",") != "app.a.bnet.com" {
		t.Fatalf("depois de aceitar = %+v", reply)
	}
	phone.Learn(t, reply.Accept.Fingerprint, reply.Accept.PublicKey, reply.Accept.CA)
	shared := phone.SharedKey
	if authorizeAs(s, signing.Token(id, shared), "app.a.bnet.com", "10.0.0.9") {
		t.Fatal("o celular entrou antes de o codigo ser confirmado")
	}
	confirmPhone(t, s, mux, phone, reply.Accept.Nonce)
	if w, body := call("/status"); w.Code != http.StatusOK || !strings.Contains(string(body), `"state":"active"`) {
		t.Fatalf("status = %d %s", w.Code, body)
	}
	bound := boundTo(t, phone.Pairing)
	if !authorizeWith(s, bound, "app.a.bnet.com", "10.0.0.9") || authorizeWith(s, bound, "outro.a.bnet.com", "10.0.0.9") {
		t.Fatal("autorizacao do token do celular errada")
	}
	if authorizeAs(s, signing.Token(id, shared), "app.a.bnet.com", "10.0.0.9") {
		t.Fatal("um celular novo entrou com o token fixo, que se copia")
	}
	checkServicesChannel(t, s, bound)
	checkPhoneCertificate(t, s, mux, phone)
	// Um nome local que nao esta exposto na malha tambem pode ser libertado; tudo
	// inclui o que o computador passar a resolver depois.
	if _, err := s.Actions.UpdateOffer(ctx, id, []string{"nao.existe.com"}, nil, false, nil, nil, nil); err == nil {
		t.Fatal("aceitou um nome que o computador nao resolve")
	}
	if _, err := s.Actions.UpdateOffer(ctx, id, []string{"loja.local.com"}, nil, false, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if !authorizeWith(s, bound, "loja.local.com", "10.0.0.9") || authorizeWith(s, bound, "novo.local.com", "10.0.0.9") {
		t.Fatal("oferta parcial errada")
	}
	// OfferMesh nil segue OfferAll sozinho: quem já tinha "Tudo" continua a ver o mapa sem mexer em nada.
	if p, err := s.Actions.UpdateOffer(ctx, id, nil, nil, true, nil, nil, nil); err != nil || !p.OfferEnabled || !p.OfferAll || p.OfferMesh != nil || !p.ShowsMeshMap() {
		t.Fatalf("libertar tudo = %+v, %v", p, err)
	}
	catalog = append(catalog, model.ResolvedName{Name: "novo.local.com", Kind: model.NameLocal, Subdomains: true})
	s.Node.Auth.Clear()
	if !authorizeWith(s, bound, "a.novo.local.com", "10.0.0.9") || authorizeWith(s, bound, "x.loja.local.com", "10.0.0.9") {
		t.Fatal("tudo devia seguir o que o computador resolve")
	}
	if _, body := call("/status"); !strings.Contains(string(body), `"loja.local.com","novo.local.com"`) {
		t.Fatalf("status sem os nomes todos: %s", body)
	}
	if s.Reconciler.SyncOnce(ctx) {
		t.Fatal("o ciclo nao devia tentar sincronizar um celular")
	}
	// A validade dos servicos acaba so com eles: o emparelhamento continua.
	soon := time.Now().Add(300 * time.Millisecond)
	if _, err := s.Actions.UpdateOffer(ctx, id, []string{"loja.local.com"}, nil, false, &soon, nil, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond)
	if p, err := store.Get(ctx, s.Node.DB, id); err != nil || p.OfferEnabled || p.State != model.StateActive || p.Offers("loja.local.com") {
		t.Fatalf("a oferta devia ter acabado: %+v %v", p, err)
	}
	cut := waitForChange(t, mux, phone)
	ended, err := s.Actions.End(ctx, id)
	if err != nil || ended.State != model.StateRevokedLocal || ended.LastError != "" {
		t.Fatalf("revogar = %+v, %v", ended, err)
	}
	cut()
	if _, body := call("/status"); !strings.Contains(string(body), model.StateRevokedLocal) {
		t.Fatalf("o celular devia ver a revogacao: %s", body)
	}
}

// checkPhoneCertificate: so se emitem certificados para nomes libertados.
func checkPhoneCertificate(t *testing.T, s *Engine, mux *http.ServeMux, phone *pairtest.Phone) {
	s.Phones.SetLeafSigner(func(key []byte, name string) (string, error) { return string(key) + ":" + name, nil })
	issue := func(name string) (int, string) {
		w := phone.Call(mux, "POST", "/certificate", map[string]string{"name": name, "publicKey": "Y2hhdmU="})
		return w.Code, w.Body.String()
	}
	if code, body := issue("app.a.bnet.com"); code != http.StatusOK || !strings.Contains(body, "chave:app.a.bnet.com") {
		t.Fatalf("certificado = %d %s", code, body)
	}
	if code, _ := issue("banco.com"); code != http.StatusForbidden {
		t.Fatalf("emitiu para um nome nao libertado: %d", code)
	}
}
