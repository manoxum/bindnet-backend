package tracecapture

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/trace"
)

func drain(c *Collector) []trace.Event {
	var found []trace.Event
	for {
		select {
		case e := <-c.queue:
			found = append(found, e)
		default:
			return found
		}
	}
}

func server(c *Collector) http.Handler {
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="notas.pdf"`)
		_, _ = w.Write([]byte("12345"))
	}
	mux.HandleFunc("GET /api/files/item/{id}/download", ok)
	mux.HandleFunc("GET /api/files/s/{token}", ok)
	mux.HandleFunc("GET /api/status", ok)
	mux.HandleFunc("POST /api/files", ok)
	mux.HandleFunc("POST /api/named", func(w http.ResponseWriter, r *http.Request) {
		c.Audit(context.WithoutCancel(r.Context()), "nginx_reloaded", "ana", nil)
	})
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nao", http.StatusUnauthorized)
	})
	return c.Wrap(mux, func(*http.Request) string { return "ana" }, mux)
}

func call(h http.Handler, method, path, body string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("User-Agent", "Mozilla (Windows NT)")
	h.ServeHTTP(httptest.NewRecorder(), r)
}

func TestWhatEntersAndLeavesIsRecorded(t *testing.T) {
	c := New(nil, nil)
	h := server(c)
	call(h, "GET", "/api/files/item/abc/download", "")
	call(h, "GET", "/api/files/item/abc/download", "")
	call(h, "GET", "/api/files/s/chave-secreta?x=1", "")
	call(h, "GET", "/api/status", "")
	call(h, "POST", "/api/files?nome=x", "abc")
	call(h, "POST", "/api/named", "")
	found := drain(c)
	if len(found) != 4 {
		t.Fatalf("%d: %+v", len(found), found)
	}
	got := found[0]
	if got.Action != "downloaded" || got.Direction != trace.Out || got.Moved != 5 || got.Channel != "files" || got.IP == "" || got.OS != "Windows" || got.Actor != "ana" || got.Object != "notas.pdf" {
		t.Fatalf("descarga: %+v", got)
	}
	if found[1].Details["route"] != "/api/files/s/{token}" {
		t.Fatalf("a chave do link ficou no rasto: %q", found[1].Object)
	}
	if found[2].Action != "posted" || found[2].Direction != trace.In || found[2].Size != 3 || found[2].Details["route"] != "/api/files" {
		t.Fatalf("envio: %+v", found[2])
	}
	if found[3].Action != "nginx_reloaded" || found[3].Channel != "nginx" && found[3].Channel != "named" || found[3].IP == "" {
		t.Fatalf("auditoria: %+v", found[3])
	}
}

func TestRepeatedRefusalsAreCounted(t *testing.T) {
	c := New(nil, nil)
	h := server(c)
	for range 5 {
		call(h, "POST", "/api/auth/login", `{"password":"x"}`)
	}
	found := drain(c)
	if len(found) != 1 || found[0].Result != "refused" || found[0].Action != "refused" {
		t.Fatalf("%+v", found)
	}
	later := c.repeats.expired(time.Now().Add(2 * repeatWindow))
	if len(later) != 1 || later[0].Details["repeated"] != 4 || later[0].IP != found[0].IP {
		t.Fatalf("contagem: %+v", later)
	}
}

func TestTunnelEntryAndExit(t *testing.T) {
	c := New(nil, nil)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/mesh/pairing/{id}/ssh", func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	})
	done := make(chan struct{})
	inner := c.Wrap(mux, func(*http.Request) string { return "" }, mux)
	live := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		inner.ServeHTTP(w, r)
	}))
	defer live.Close()
	if response, err := http.Get(live.URL + "/api/mesh/pairing/11111111-2222-3333-4444-555555555555/ssh"); err == nil {
		_ = response.Body.Close()
	}
	<-done
	found := drain(c)
	if len(found) != 2 || found[0].Action != "connected" || found[1].Action != "disconnected" || found[0].Channel != "ssh" || found[0].PairingID == "" {
		t.Fatalf("%+v", found)
	}
}

func TestRelayedWithoutARouteIsRecorded(t *testing.T) {
	c := New(nil, nil)
	mux := http.NewServeMux()
	relay := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	call(c.Wrap(mux, func(*http.Request) string { return "" }, relay), "POST", "/api/outro", "abc")
	call(c.Wrap(mux, func(*http.Request) string { return "" }, mux), "POST", "/api/nada", "")
	found := drain(c)
	if len(found) != 1 || found[0].Action != "relayed" || found[0].Object != "/api/outro" {
		t.Fatalf("%+v", found)
	}
}

func TestHeartbeatsStayOutAndFailedRetriesCollapse(t *testing.T) {
	c := New(nil, nil)
	for range 3 {
		c.Report(trace.Event{Channel: "ssh", Action: "refused", Result: "failed", Object: "Portatil"})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/projects/computer", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /api/broken", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	h := c.Wrap(mux, func(*http.Request) string { return "" }, mux)
	for range 3 {
		call(h, "PUT", "/api/projects/computer", "{}")
		call(h, "POST", "/api/broken", "")
	}
	if found := drain(c); len(found) != 2 || found[0].Source != "backend" || found[1].Result != "failed" {
		t.Fatalf("%+v", found)
	}
}
