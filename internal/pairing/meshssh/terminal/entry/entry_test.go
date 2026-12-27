package entry

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestFromPanel(t *testing.T) {
	cases := []struct {
		name, proto, host, origin, site string
		ok                              bool
	}{
		{"painel", "https", "admin.local", "https://admin.local", "same-origin", true},
		{"tunel que troca o Host", "https", "admin.local", "https://casa.exemplo.com", "same-origin", true},
		{"browser antigo", "https", "admin.local", "https://admin.local", "", true},
		{"browser antigo, outro site", "https", "admin.local", "https://mau.com", "", false},
		{"outro site", "https", "admin.local", "https://mau.com", "cross-site", false},
		{"subdominio vizinho", "https", "admin.local", "https://app.local", "same-site", false},
		{"outra porta", "https", "admin.local", "https://admin.local:8443", "", false},
		{"sem HTTPS", "http", "admin.local", "http://admin.local", "same-origin", false},
		{"pagina http", "https", "admin.local", "http://admin.local", "", false},
		{"sem origem", "https", "admin.local", "", "same-origin", false},
		{"origem nula", "https", "admin.local", "null", "", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = c.host
		r.Header.Set("X-Forwarded-Proto", c.proto)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		if err := FromPanel(r); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestTicketsAreSingleUseAndBoundToTheSession(t *testing.T) {
	var tickets Tickets
	now := time.Now()
	issue := func() string {
		value, err := tickets.Issue("s1", "p1", now)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	value := issue()
	if pairing, ok := tickets.Redeem(value, "s1", now); !ok || pairing != "p1" {
		t.Fatal("o bilhete certo devia servir")
	}
	if _, ok := tickets.Redeem(value, "s1", now); ok {
		t.Error("serviu duas vezes")
	}
	if _, ok := tickets.Redeem(issue(), "s2", now); ok {
		t.Error("serviu noutra sessao")
	}
	if _, ok := tickets.Redeem(issue(), "s1", now.Add(ticketLifetime)); ok {
		t.Error("serviu fora de prazo")
	}
	if _, ok := tickets.Redeem("", "", now); ok {
		t.Error("vazio serviu")
	}
	for range maxTickets {
		_, _ = tickets.Issue("s1", "p1", now)
	}
	if _, err := tickets.Issue("s1", "p1", now); err == nil {
		t.Error("sem limite de bilhetes")
	}
	if _, err := tickets.Issue("s1", "p1", now.Add(ticketLifetime)); err != nil {
		t.Error("os bilhetes velhos deviam libertar lugar")
	}
}

func TestSlots(t *testing.T) {
	var slots Slots
	var release func()
	for range MaxPerNode {
		release, _ = slots.Take("a")
	}
	if _, ok := slots.Take("a"); ok {
		t.Error("passou o limite por no")
	}
	release()
	release() // repetir nao liberta outro lugar
	if _, ok := slots.Take("a"); !ok {
		t.Error("o lugar devolvido devia servir")
	}
	if _, ok := slots.Take("a"); ok {
		t.Error("release repetida libertou a mais")
	}
	for range MaxOpen - MaxPerNode {
		slots.Take("b")
	}
	if _, ok := slots.Take("c"); ok {
		t.Error("passou o limite total")
	}
}
