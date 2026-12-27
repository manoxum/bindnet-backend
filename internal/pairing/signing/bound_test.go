package signing

import (
	"encoding/pem"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

const boundKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestATokenIsWorthNothingWithAnotherCertificate(t *testing.T) {
	mine, other := []byte("certificado"), []byte("outro")
	token := Bound("id", boundKey, mine)
	if !HoldsBound("id", boundKey, token, mine) {
		t.Fatal("recusou quem o tem")
	}
	for name, ok := range map[string]bool{
		"outro certificado":    HoldsBound("id", boundKey, token, other),
		"sem certificado":      HoldsBound("id", boundKey, token, nil),
		"outro emparelhamento": HoldsBound("ie", boundKey, token, mine),
		"outra chave":          HoldsBound("id", strings.Repeat("b", 64), token, mine),
		"token antigo":         HoldsBound("id", boundKey, Token("id", boundKey), mine),
	} {
		if ok {
			t.Error("aceitou:", name)
		}
	}
	// Como o nginx o passa.
	escaped := strings.ReplaceAll(url.QueryEscape(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: mine}))), "+", "%20")
	if string(ClientCertificate(escaped)) != string(mine) || ClientCertificate("%zz") != nil || ClientCertificate("") != nil {
		t.Fatal("nao leu o certificado do nginx")
	}
}

func TestARefusalOnlyAnswersItsRequest(t *testing.T) {
	now, request := time.Unix(1_800_000_000, 0), http.Header{}
	request.Set(HeaderChallenge, NewChallenge())
	request.Set(HeaderSignature, "assinatura")
	answer := http.Header{}
	SignRefusal(answer, request, "id", boundKey, http.StatusGone, now)
	if !RefusalProven(answer, request, "id", boundKey, http.StatusGone, now) {
		t.Fatal("recusou a verdadeira")
	}
	another := request.Clone()
	another.Set(HeaderChallenge, NewChallenge())
	plain := http.Header{}
	plain.Set(HeaderFinal, "id")
	for name, ok := range map[string]bool{
		"outro codigo":       RefusalProven(answer, request, "id", boundKey, http.StatusForbidden, now),
		"outro pedido":       RefusalProven(answer, another, "id", boundKey, http.StatusGone, now),
		"velha":              RefusalProven(answer, request, "id", boundKey, http.StatusGone, now.Add(time.Hour)),
		"outra chave":        RefusalProven(answer, request, "id", strings.Repeat("b", 64), http.StatusGone, now),
		"so o identificador": RefusalProven(plain, request, "id", boundKey, http.StatusGone, now),
	} {
		if ok {
			t.Error("aceitou:", name)
		}
	}
	old := http.Header{}
	if SignRefusal(old, http.Header{}, "id", boundKey, http.StatusGone, now); old.Get(HeaderFinal) != "id" {
		t.Error("um no antigo deixou de perceber a recusa")
	}
}
