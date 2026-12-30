package tracecapture

import (
	"context"
	"net/http"
	"time"

	"bindnet/backend/internal/trace"
)

// Wrap regista o que passa por next. routes so serve para saber o padrao da
// rota; user devolve quem tem sessao no painel.
func (c *Collector) Wrap(routes *http.ServeMux, user func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := routes.Handler(r)
		o := originOf(r, pattern)
		ctx, ref := trace.WithRef(context.WithValue(r.Context(), originKey{}, o))
		r = r.WithContext(ctx)
		started := time.Now()
		base := trace.Event{Channel: o.channel, IP: o.ip, PairingID: o.pairing, OS: system(o.agent)}
		method, length := r.Method, r.ContentLength
		add := func(e trace.Event, collapse bool, key string) bool {
			// A sessao so se le quando ha o que registar.
			e.Channel, e.IP, e.PairingID, e.OS, e.Actor = base.Channel, base.IP, base.PairingID, base.OS, user(r)
			e.BackupRef = ref.Value()
			if e.Details == nil {
				e.Details = map[string]any{}
			}
			if o.agent != "" {
				e.Details["agent"] = o.agent
			}
			if collapse && !c.repeats.pass(key+"|"+o.ip+"|"+e.Object+"|"+e.Result, e, time.Now()) {
				return false
			}
			c.Add(e)
			return true
		}
		// Um tunel (SSH, pastas, terminal) dura: regista-se a entrada e a saida.
		tunnel, open := trace.Event{Action: "connected", Direction: trace.In, Result: "ok", Object: object(pattern, r)}, false
		if pattern == "" {
			tunnel.Object = ""
		}
		out := &response{ResponseWriter: w}
		out.upgraded = func() { open = add(tunnel, true, "connected") }
		next.ServeHTTP(out, r)
		if out.hijacked {
			if open {
				tunnel.Action, tunnel.At = "disconnected", time.Time{}
				tunnel.Details = map[string]any{"seconds": int64(time.Since(started).Seconds())}
				add(tunnel, false, "")
			}
			return
		}
		status := out.status
		if status == 0 {
			status = http.StatusOK
		}
		r.Method = method
		e, collapse, keep := classify(pattern, r, status)
		if !keep || o.audited.Load() {
			return
		}
		switch {
		case e.Direction == trace.Out:
			e.Size, e.Moved = out.bytes, out.bytes
		case length > 0:
			e.Size, e.Moved = length, length
		}
		e.At, e.Details = started, map[string]any{"status": status, "method": method}
		if name := fileName(pattern, r, out.Header()); name != "" {
			e.Details["route"], e.Object = e.Object, name
		}
		add(e, collapse, method+pattern)
	})
}
