package resume

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name string `json:"name"`
		Policy
		GapSeconds int  `json:"gapSeconds"`
		SameAsker  bool `json:"sameAsker"`
		Restarted  bool `json:"restarted"`
		AgeSeconds int  `json:"ageSeconds"`
		Resume     bool `json:"resume"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatal("casos ilegíveis", err)
	}
	for _, c := range cases {
		m := Moment{Gap: time.Duration(c.GapSeconds) * time.Second, SameAsker: c.SameAsker, Restarted: c.Restarted, Age: time.Duration(c.AgeSeconds) * time.Second}
		if got := c.Policy.Resume(m); got != c.Resume {
			t.Errorf("%s: retoma = %v", c.Name, got)
		}
	}
}

func TestPolicyLimits(t *testing.T) {
	for _, bad := range []Policy{{ResumeMinutes: 5}, {ResumeMinutes: -1}, {ReaskHours: -1}, {ReaskHours: maxReaskHours + 1}} {
		if bad.validate() == nil {
			t.Errorf("aceitou %+v", bad)
		}
	}
	if Default.validate() != nil {
		t.Error("o valor por omissão tem de valer")
	}
}

func TestLedger(t *testing.T) {
	l, now := newLedger(), time.Now()
	if since, _ := l.at("a"); since != 0 {
		t.Fatal("o backend arranca sem autorizações")
	}
	l.authorize("a", now)
	first, _ := l.at("a")
	l.authorize("a", now)
	if second, _ := l.at("a"); second <= first {
		t.Fatal("o carimbo tem de crescer")
	}
	l.observe(json.RawMessage(`{"nodes":{"a":{"gated":true}}}`))
	if _, gated := l.at("a"); !gated {
		t.Fatal("o agente trancou")
	}
	l.authorize("a", now)
	if _, gated := l.at("a"); gated {
		t.Fatal("autorizar destranca")
	}
	l.lock("a")
	if since, _ := l.at("a"); since != 0 {
		t.Fatal("bloquear tira a autorização")
	}
}
