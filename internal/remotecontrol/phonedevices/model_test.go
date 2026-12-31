package phonedevices

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"bindnet/backend/internal/trace"
)

// Valores de referência, calculados à parte (HMAC-SHA256).
const (
	wantID  = "3d2b9dacef5c9c9008611596e2879e6b"
	wantKey = "b487ddb76d9585e48262bfec31e47841efe72fee4114864169d38ae2a24377f2"
)

func TestGrantTerms(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		minutes int
		later   time.Duration
		want    string
	}{
		{60, 59 * time.Minute, StateActive},
		{60, 60 * time.Minute, StateEnded},
		{0, 10000 * time.Hour, StateActive},
		{onceMinutes, time.Hour, StateActive},
	} {
		var g Grant
		g.allow("a", c.minutes, now)
		if got := g.at(now.Add(c.later)).State; got != c.want {
			t.Errorf("%d min ao fim de %v: %s, esperava %s", c.minutes, c.later, got, c.want)
		}
	}
	if (Grant{}).at(now).State != StateNone {
		t.Error("sem registo tem de estar desligado")
	}
	old := now.Add(-askedFor)
	if g := (Grant{AskedAt: &old, AskedMinutes: 60}).at(now); g.Asked || g.AskedMinutes != 0 {
		t.Error("um pedido velho não pode aparecer no celular")
	}
}

func TestMinutes(t *testing.T) {
	for minutes, ok := range map[int]bool{-2: false, -1: true, 0: true, 60: true, maxMinutes: true, maxMinutes + 1: false} {
		if (validMinutes(minutes) == nil) != ok {
			t.Errorf("%d", minutes)
		}
	}
}

func TestCardKeysAreTheirOwn(t *testing.T) {
	shared := "abababababababababababababababababababababababababababababababab"
	id, key := cardKeys(shared, "00112233445566778899aabbccddeeff")
	other, otherKey := cardKeys(shared, "ffeeddccbbaa99887766554433221100")
	if len(id) != 32 || len(key) != 64 || id == other || key == otherKey || key == shared {
		t.Errorf("chaves %s %s", id, key)
	}
	// O mesmo valor no teste do app (DeviceSecretTest).
	if id != wantID || key != wantKey {
		t.Errorf("derivação mudou: %s %s", id, key)
	}
}

func TestCardsStayNearby(t *testing.T) {
	if got := nearby([]string{"gateway", "network", "usb", "bluetooth"}); !slices.Equal(got, []string{"network", "usb"}) {
		t.Errorf("%v", got)
	}
}

func TestWish(t *testing.T) {
	if err := (Wish{Quality: "1080p"}).valid(); err != nil {
		t.Error(err)
	}
	for _, body := range []string{`{"quality":"8k"}`, `{"facing":"front"}`, `{"torch":true}`, `{}`} {
		var w Wish
		if json.Unmarshal([]byte(body), &w) == nil && w.valid() == nil {
			t.Errorf("aceitou %s", body)
		}
	}
}

func TestObserveIgnoresBrokenStatus(t *testing.T) {
	s := New(nil, nil, func() {})
	now := time.Now()
	for _, raw := range []string{``, `[]`, `{"cards":[]}`, `{"cards":{"n":{"camera":3}}}`, `{"cards":{"n":{"camera":{"state":7}}}}`, `{"cards":{"n":{"screen":{"state":"on"}}}}`} {
		s.Observe(json.RawMessage(raw), now)
	}
	if len(s.uses) != 0 {
		t.Errorf("%v", s.uses)
	}
	s.Observe(json.RawMessage(`{"cards":{"n":{"camera":{"state":"on"}}}}`), now)
	if !s.uses[slot{"n", Camera}].started {
		t.Error("não viu a câmara no ar")
	}
}

// Nunca o canal "remote-control" (com hífen): internal/trace recusa-o (clean.go).
func TestReportDeviceGoesToTrace(t *testing.T) {
	var got trace.Event
	trace.SetSink(func(e trace.Event) { got = e })
	defer trace.SetSink(func(trace.Event) {})
	reportDevice(Camera, "n", StateNone, StateActive)
	if got.Channel != "phone_devices" || got.Action != "camera_used" || got.Object != Camera {
		t.Errorf("%+v", got)
	}
	reportDevice(Microphone, "n", StateActive, StateEnded)
	if got.Action != "session_ended" || got.Object != Microphone {
		t.Errorf("%+v", got)
	}
	got = trace.Event{}
	reportDevice(Camera, "n", StateActive, StateActive)
	if got.Action != "" {
		t.Error("sem mudança de estado não devia registar nada")
	}
}
