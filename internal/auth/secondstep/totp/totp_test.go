package totp

import (
	"net/url"
	"testing"
	"time"
)

// Vetores do apendice B do RFC 6238 (SHA1), nos ultimos 6 digitos.
func TestRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := Code(secret, unix/Period); got != want {
			t.Errorf("%d: %s, esperado %s", unix, got, want)
		}
	}
}

func TestMatchKeepsAShortWindow(t *testing.T) {
	secret, err := NewSecret()
	if err != nil || len(secret) != secretSize {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	step := now.Unix() / Period
	for offset := int64(-3); offset <= 3; offset++ {
		found, ok := Match(secret, Code(secret, step+offset), now)
		if ok != (offset >= -1 && offset <= 1) || ok && found != step+offset {
			t.Errorf("desvio %d: aceite=%v passo=%d", offset, ok, found-step)
		}
	}
	other, _ := NewSecret()
	for _, code := range []string{"", "12345", "1234567", "abcdef", Code(other, step)} {
		if _, ok := Match(secret, code, now); ok {
			t.Errorf("aceite: %q", code)
		}
	}
}

func TestURI(t *testing.T) {
	parsed, err := url.Parse(URI([]byte("12345678901234567890"), "Bindnet", "maria silva"))
	if err != nil || parsed.Scheme != "otpauth" || parsed.Host != "totp" || parsed.Path != "/Bindnet:maria silva" {
		t.Fatalf("%v %v", parsed, err)
	}
	if query := parsed.Query(); query.Get("secret") != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || query.Get("issuer") != "Bindnet" {
		t.Fatalf("%v", query)
	}
}
