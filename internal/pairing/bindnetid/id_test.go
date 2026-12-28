package bindnetid

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/model"
)

// Os mesmos numeros que o teste do app Android (BindnetIdTest.kt).
func TestOf(t *testing.T) {
	for fingerprint, want := range map[string]string{
		strings.Repeat("33d9", 8):             "540 410 386 505",
		strings.Repeat("0123456789abcdef", 2): "978 216 305 555",
		strings.Repeat("ab", 32):              "684 939 289 426",
		"":                                    "",
	} {
		if got := Of(fingerprint); got != want {
			t.Errorf("%q: %q", fingerprint, got)
		}
	}
}

func TestParse(t *testing.T) {
	for raw, want := range map[string]bool{"540 410 386 505": true, "540410386505": true, " 540-410-386-505 ": true,
		"192.168.100.200": false, "54041038650": false, "5404103865050": false, "54041038650a": false,
		"https://540410386505.example": false, "540410386505:8531": false, "": false} {
		if id, ok := Parse(raw); ok != want || ok && id != "540 410 386 505" {
			t.Errorf("%q: %q %v", raw, id, ok)
		}
	}
}

func TestResolve(t *testing.T) {
	peer, id := strings.Repeat("33d9", 8), "540 410 386 505"
	found := []model.Found{{Address: "10.0.0.2:8531", Fingerprint: peer}, {Address: "10.0.0.9:8531", Fingerprint: strings.Repeat("ab", 32)},
		{Address: "192.168.1.2:8531", Fingerprint: peer}}
	address, extra, err := Resolve(id, "me", found)
	if err != nil || address != "10.0.0.2:8531" || !slices.Equal(extra, []string{"192.168.1.2:8531"}) {
		t.Fatal(address, extra, err)
	}
	if _, _, err := Resolve(id, peer, found); !errors.Is(err, ErrSelf) {
		t.Fatal(err)
	}
	if _, _, err := Resolve("000 000 000 000", "me", found); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
