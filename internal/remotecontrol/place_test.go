package remotecontrol

import (
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/pairing/media"
)

func TestTheSamePublicAddressOpensWithAPIN(t *testing.T) {
	media.LearnBridges([]string{"10.91.0.1"})
	defer media.LearnBridges(nil)
	const own = "203.0.113.7"
	for _, c := range []struct {
		channel, source, claimed, own string
		inside, near                  bool
	}{
		{"direct", own, "", own, false, true},
		{"direct", "10.91.0.1", own, own, false, true}, // a ponte esconde: conta o que declara
		{"direct", "10.91.0.1", "", own, false, false}, // a ponte, so por si, nunca
		{"direct", "10.91.0.1", "198.51.100.9", own, false, false},
		{"direct", "198.51.100.9", own, own, false, false}, // o que se ve manda
		{"direct", "10.91.0.1", own, "", false, false},     // STUN desligado
		{"direct", "10.91.0.1", own, own, true, false},     // por um fio
		{"gateway", "10.91.0.1", own, own, false, false},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.Header.Set("X-Bindnet-Channel", c.channel)
		r.Header.Set("X-Forwarded-For", c.source)
		if got := samePlace(r, arriving{inside: c.inside}, c.claimed, c.own); got != c.near {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
