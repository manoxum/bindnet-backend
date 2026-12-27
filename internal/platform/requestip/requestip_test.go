package requestip

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPIgnoresWhatTheClientWrote(t *testing.T) {
	for want, headers := range map[string][]string{
		"192.168.12.7":  {"192.168.12.7"},
		"192.168.12.8":  {"192.168.12.7, 192.168.12.8"},
		"192.168.12.9":  {"192.168.12.7", "192.168.12.9"},
		"203.0.113.200": nil,
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "203.0.113.200:1234"
		for _, value := range headers {
			r.Header.Add("X-Forwarded-For", value)
		}
		if got := ClientIP(r); got != want {
			t.Errorf("%v: %s, esperava %s", headers, got, want)
		}
	}
}
