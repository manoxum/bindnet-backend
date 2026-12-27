package stun

import (
	"database/sql"
	"errors"
	"testing"
)

func TestServerIsNameAndPort(t *testing.T) {
	for _, good := range []string{"", Default, "stun.exemplo.pt:19302", "1.2.3.4:3478", "[2606:4700::1]:3478"} {
		if _, err := Clean(good); err != nil {
			t.Errorf("recusou %q: %v", good, err)
		}
	}
	for _, bad := range []string{"stun.cloudflare.com", "stun:x:3478", "host:0", "host:70000", "host:abc", ":3478",
		"ho st:3478", "stun://host:3478", "a@b:3478", "-a:3478", "host:3478/x", "h\n:3478"} {
		if _, err := Clean(bad); err == nil {
			t.Errorf("aceitou %q", bad)
		}
	}
}

// Sem escolha vale a omissao; vazio ou estragado desliga; falhar a ler nao inventa.
func TestStoredValue(t *testing.T) {
	if got, err := stored("", sql.ErrNoRows); got != Default || err != nil {
		t.Fatal(got, err)
	}
	for _, value := range []string{"", "lixo"} {
		if got, err := stored(value, nil); got != "" || err != nil {
			t.Fatal(value, got, err)
		}
	}
	if got, err := stored("", errors.New("sem base")); got != "" || err == nil {
		t.Fatal(got, err)
	}
}
