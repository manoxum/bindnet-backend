package signing

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// O mesmo vetor esta em services/bindnet-worker/dns/internal/core/pairing_test.go.
func TestSignKnownVector(t *testing.T) {
	got := Sign("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff", "GET", "/discover/routes", 1700000000, nil)
	if got != "996b156d9617b248172fc0c4a69c5f05886bc2d1d1c4e2736da44c7156a24d51" {
		t.Fatalf("Sign = %s", got)
	}
}

func TestKeyExchangeAndToken(t *testing.T) {
	privA, pubA, _ := NewKeyPair()
	privB, pubB, _ := NewKeyPair()
	sharedA, err := DeriveSharedKey(privA, pubB)
	if err != nil {
		t.Fatal(err)
	}
	sharedB, _ := DeriveSharedKey(privB, pubA)
	if sharedA != sharedB || len(sharedA) != 64 {
		t.Fatalf("chaves partilhadas diferentes: %s %s", sharedA, sharedB)
	}
	if VerificationCode(pubA, pubB) != VerificationCode(pubB, pubA) {
		t.Fatal("o código de verificação tem de ser igual nos dois lados")
	}
	token := Token("id-1", sharedA)
	if !strings.HasPrefix(token, "id-1.") || token == Token("id-1", strings.Repeat("0", 64)) {
		t.Fatalf("token inesperado: %s", token)
	}
	now := time.Now()
	signature := Sign(sharedA, "POST", "/api/mesh/pairing/x/revoke", now.Unix(), []byte("{}"))
	if err := Verify(sharedB, "POST", "/api/mesh/pairing/x/revoke", strconv.FormatInt(now.Unix(), 10), signature, []byte("{}"), now); err != nil {
		t.Fatal(err)
	}
	if err := Verify(sharedB, "POST", "/api/mesh/pairing/x/revoke", strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10), signature, []byte("{}"), now); err == nil {
		t.Fatal("assinatura antiga aceite")
	}
}

// Vetores partilhados com o app Android (services/bindnet-android/core,
// PairingCryptoTest): se mudarem aqui, o celular deixa de se entender com este
// Bindnet e a mudanca tem de ser avaliada como quebra de compatibilidade.
func TestMobileCryptoVectors(t *testing.T) {
	const (
		private = "77076d0a7318a57d3c16c17251b266452dfa2f2a9c0ae7e4b9e0d7d2e4a7a4a1"
		peer    = "de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f"
		id      = "11111111-2222-4333-8444-555555555555"
	)
	shared, err := DeriveSharedKey(private, peer)
	if err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2]string{
		"chave":      {shared, "b5d0a7b306726cc4558e6960bf7fdc59ef7a5724d154e090bf9fb2c894277f51"},
		"assinatura": {Sign(shared, "GET", "/api/mesh/pairing/"+id+"/status", 1766650000, nil), "6d5528f1b4d8d1b73a579a37796f9ef9ca24db1701fcc53bf9a52eebb8b9d1f1"},
		"token":      {Token(id, shared), id + ".f9f161cb233787e0dc60a252ceca776ee2dc005258eb0574"},
		"codigo":     {VerificationCode(peer, "ab"+peer[2:]), "975 972"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %s, esperado %s", name, pair[0], pair[1])
		}
	}
}
