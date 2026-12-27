package history

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

const pairID = "11111111-2222-4333-8444-555555555555"

var start = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

func status(sessions string) json.RawMessage {
	return json.RawMessage(`{"nodes":{"` + pairID + `":{"connected":true,"sessions":[` + sessions + `]}}}`)
}

const seeing = `{"kind":"control","direction":"in","uses":["control","image"],"medium":"network"}`

func only(t *testing.T, l *Ledger) Session {
	t.Helper()
	if len(l.waiting) != 1 {
		t.Fatalf("queria uma so sessao: %+v", l.waiting)
	}
	for _, s := range l.waiting {
		return s
	}
	panic("vazio")
}

func TestShortFailuresAndChannelsStayInOneSession(t *testing.T) {
	l := New(nil)
	l.Observe(status(seeing), start)
	for i := 1; i <= 10; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		l.Observe(status(``), at)
		l.Observe(status(strings.Replace(seeing, "network", []string{"usb", "network"}[i%2], 1)), at.Add(40*time.Second))
	}
	l.Observe(status(strings.Replace(seeing, `"image"`, `"sound"`, 1)), start.Add(12*time.Minute-10*time.Second))
	l.Observe(status(``), start.Add(12*time.Minute))
	l.expire(start.Add(16 * time.Minute))
	if s := only(t, l); s.EndedAt != nil {
		t.Fatalf("ainda podia voltar: %+v", s)
	}
	l.expire(start.Add(18 * time.Minute))
	s := only(t, l)
	if s.EndedAt == nil || !s.EndedAt.Equal(start.Add(12*time.Minute)) || s.Approximate {
		t.Fatalf("fim: %+v", s)
	}
	if !slices.Equal(s.Uses, []string{"control", "image", "sound"}) || len(s.Channels) != 11 || s.Channels[1].Medium != "usb" {
		t.Fatalf("uso e canais: %v %v", s.Uses, s.Channels)
	}
}

func TestLongPauseStartsAnotherSession(t *testing.T) {
	l := New(nil)
	l.Observe(status(seeing), start)
	l.Observe(status(``), start.Add(time.Minute))
	l.Observe(status(seeing), start.Add(7*time.Minute))
	if len(l.waiting) != 2 {
		t.Fatalf("%+v", l.waiting)
	}
}

func TestSilenceMakesTheEndApproximate(t *testing.T) {
	// O programa caiu e nunca mais falou.
	l := New(nil)
	l.Observe(status(seeing), start)
	l.expire(start.Add(Grace + time.Second))
	if s := only(t, l); !s.Approximate || !s.EndedAt.Equal(start) {
		t.Fatalf("%+v", s)
	}
	// Caiu e voltou sem sessao: a hora do fim tambem nao se sabe.
	l = New(nil)
	l.Observe(status(seeing), start)
	l.Observe(status(``), start.Add(time.Minute))
	l.expire(start.Add(10 * time.Minute))
	if s := only(t, l); !s.Approximate || !s.EndedAt.Equal(start) {
		t.Fatalf("%+v", s)
	}
}

func TestEndedAgreementClosesAtOnceAndStaysClosed(t *testing.T) {
	l := New(nil)
	l.Observe(status(seeing), start)
	l.End(pairID, Control, start.Add(3*time.Second))
	// O agente ainda conta a sessao antiga por um instante.
	l.Observe(status(seeing), start.Add(4*time.Second))
	if s := only(t, l); s.EndedAt == nil || s.Approximate || !s.EndedAt.Equal(start.Add(3*time.Second)) {
		t.Fatalf("%+v", s)
	}
	l.Observe(status(``), start.Add(5*time.Second))
	l.Observe(status(seeing), start.Add(6*time.Second))
	if len(l.waiting) != 2 {
		t.Fatal("um acordo novo tem de contar")
	}
	l.Keep(Control, map[string]bool{}, start.Add(7*time.Second))
	if len(l.open) != 0 {
		t.Fatal("o prazo acabou e a sessao ficou aberta")
	}
}

func TestOnlyKnownWordsAreKept(t *testing.T) {
	found, ok := Read(status(`{"kind":"control","direction":"out","uses":["image","senha do banco"],"medium":"Janela: e-mail"},
		{"kind":"texto","direction":"out"},{"kind":"display","direction":"x"}`))
	if !ok || len(found) != 1 || !slices.Equal(found[0].Uses, []string{"image"}) || found[0].Medium != "" {
		t.Fatalf("%+v", found)
	}
	for _, broken := range []string{``, `[]`, `{"nodes":3}`, `{"nodes":{"a":{"sessions":"x"}}}`} {
		if _, ok := Read(json.RawMessage(broken)); ok {
			t.Errorf("aceitou %q", broken)
		}
	}
	// Agente anterior: so diz quem controla.
	old := `{"nodes":{"a":{"controlled":true,"links":[{"kind":"usb","use":"control"}]},"b":{"controlling":true,"projecting":true}}}`
	found, _ = Read(json.RawMessage(old))
	if len(found) != 1 || found[0].Direction != In || found[0].Medium != "usb" {
		t.Fatalf("%+v", found)
	}
}

func TestManyChannelChangesAreBounded(t *testing.T) {
	l := New(nil)
	for i := range 500 {
		l.Observe(status(strings.Replace(seeing, "network", []string{"network", "usb"}[i%2], 1)), start.Add(time.Duration(i)*time.Second))
	}
	if s := only(t, l); len(s.Channels) != maxChannels || !s.Channels[0].At.Equal(start) {
		t.Fatalf("%d canais", len(s.Channels))
	}
}

func BenchmarkObserve(b *testing.B) {
	l, line := New(nil), status(seeing)
	for i := range b.N {
		l.Observe(line, start.Add(time.Duration(i)*time.Second))
	}
}
