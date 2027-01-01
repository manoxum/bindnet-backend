package auth

import (
	"net/http/httptest"
	"testing"
)

func TestOtherLocalSitesCannotGiveOrders(t *testing.T) {
	for _, one := range []struct {
		method, from, upgrade, origin string
		refused                       bool
	}{
		{"POST", "same-site", "", "", true}, {"DELETE", "cross-site", "", "", true}, {"GET", "same-site", "websocket", "", true},
		{"POST", "", "", "http://loja.local.com", true}, {"POST", "", "", "null", true}, {"POST", "", "", "http://example.com:8080", false},
		{"POST", "same-origin", "", "", false}, {"PUT", "none", "", "", false}, {"POST", "", "", "", false}, {"GET", "cross-site", "", "", false}, {"GET", "same-origin", "websocket", "", false},
	} {
		r := httptest.NewRequest(one.method, "/api/x", nil)
		r.Header.Set("Sec-Fetch-Site", one.from)
		r.Header.Set("Upgrade", one.upgrade)
		r.Header.Set("Origin", one.origin)
		if foreignOrder(r) != one.refused {
			t.Errorf("%+v", one)
		}
	}
}
