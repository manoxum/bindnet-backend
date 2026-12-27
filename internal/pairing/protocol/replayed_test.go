package protocol

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/signing"
)

// Quem escuta a rede (canal direto em HTTP) copia um pedido assinado e volta a
// envia-lo mais tarde, leituras incluidas.
func TestVerifiedRefusesACopiedRequest(t *testing.T) {
	p := model.Pairing{ID: "11111111-1111-4111-8111-111111111111", SharedKey: strings.Repeat("ab", 32)}
	signed := func(method string, sentAgo time.Duration) *http.Request {
		path, body := "/api/mesh/pairing/"+p.ID+"/control", []byte(`{"action":"request"}`)
		at := time.Now().Add(-sentAgo).Unix()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set(signing.HeaderPairingID, p.ID)
		r.Header.Set(signing.HeaderTimestamp, strconv.FormatInt(at, 10))
		r.Header.Set(signing.HeaderSignature, signing.Sign(p.SharedKey, method, path, at, body))
		return r
	}
	body := []byte(`{"action":"request"}`)
	first := signed(http.MethodPost, time.Minute)
	// O pedido original chegou ha um minuto.
	signing.Seen.Fresh(p.ID, first.Header.Get(signing.HeaderSignature), first.Header.Get(signing.HeaderTimestamp), time.Now().Add(-time.Minute))
	if Verified(first, p, body) {
		t.Fatal("a cópia de um pedido já aceite voltou a passar")
	}
	if fresh := signed(http.MethodPost, 0); !Verified(fresh, p, body) || !Verified(fresh, p, body) {
		t.Fatal("um pedido novo, e a sua repetição imediata, têm de passar")
	}
	read := signed(http.MethodGet, time.Minute)
	signing.Seen.Fresh(p.ID, read.Header.Get(signing.HeaderSignature), read.Header.Get(signing.HeaderTimestamp), time.Now().Add(-time.Minute))
	if Verified(read, p, body) {
		t.Fatal("a cópia de uma leitura (que pode abrir uma ligação) voltou a passar")
	}
}

// Um no que ja mostrou a assinatura nova nao desce a antiga; e o pedido de um lado
// nao serve devolvido a ele.
func TestVerifiedNeverGoesBack(t *testing.T) {
	mine := model.Pairing{ID: "22222222-1111-4111-8111-111111111111", SharedKey: strings.Repeat("ab", 32), Role: model.RoleReceiver, SignatureVersion: 1}
	peer := mine
	peer.Role = model.RoleIssuer
	path := "/api/mesh/pairing/" + mine.ID + "/agent"
	request := func(from model.Pairing) *http.Request {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		SignRequest(r.Header, from, http.MethodGet, path, nil)
		return r
	}
	first := request(peer)
	if !Verified(first, mine, nil) || Verified(first, mine, nil) {
		t.Fatal("um pedido novo passa, e só uma vez")
	}
	if Verified(request(mine), mine, nil) {
		t.Fatal("aceitou um pedido deste lado devolvido por outro")
	}
	old := request(peer)
	old.Header.Del(signing.HeaderProof)
	if !Verified(old, mine, nil) {
		t.Fatal("um nó antigo tem de continuar a servir")
	}
	mine.SignatureVersion = 2
	old = request(peer)
	old.Header.Del(signing.HeaderProof)
	if Verified(old, mine, nil) {
		t.Fatal("desceu à assinatura antiga")
	}
}

// Quem esta no meio nao inventa, troca nem retira a assinatura de uma resposta.
func TestAnswersAreBoundToTheRequest(t *testing.T) {
	server := model.Pairing{ID: "33333333-1111-4111-8111-111111111111", SharedKey: strings.Repeat("ab", 32), Role: model.RoleReceiver}
	client := server
	client.Role = model.RoleIssuer
	path := "/api/mesh/pairing/" + server.ID + "/status"
	ask := func() (string, *httptest.ResponseRecorder) {
		r, w := httptest.NewRequest(http.MethodGet, path, nil), httptest.NewRecorder()
		SignRequest(r.Header, client, http.MethodGet, path, nil)
		WriteSigned(w, r, server, StatusMessage{State: model.StateActive})
		return r.Header.Get(signing.HeaderProof), w
	}
	request, answer := ask()
	body := answer.Body.Bytes()
	for _, version := range []int{1, 2} {
		client.SignatureVersion = version
		if err := CheckAnswer(answer.Header(), client, path, request, body); err != nil {
			t.Fatal(version, err)
		}
		if other, _ := ask(); CheckAnswer(answer.Header(), client, path, other, body) == nil {
			t.Fatal("aceitou a resposta a outro pedido")
		}
		if CheckAnswer(answer.Header(), client, path, request, []byte(`{"state":"revoked_local"}`)) == nil || CheckAnswer(http.Header{}, client, path, request, body) == nil {
			t.Fatal("aceitou uma resposta trocada ou sem assinatura")
		}
	}
	answer.Header().Del(signing.HeaderProof)
	if CheckAnswer(answer.Header(), client, path, request, body) == nil {
		t.Fatal("desceu à assinatura antiga")
	}
}
