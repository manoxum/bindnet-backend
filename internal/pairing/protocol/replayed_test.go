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
// envia-lo mais tarde: so as leituras podem repetir-se.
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
	if !Verified(read, p, body) || !Verified(read, p, body) {
		t.Fatal("as leituras podem repetir-se")
	}
}
