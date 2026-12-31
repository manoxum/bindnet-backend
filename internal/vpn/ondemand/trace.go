// trace.go liga o arranque/paragem automaticos do contentor de VPN
// (vpn-egress, vpn-snx) ao rasto auditavel (internal/trace): so a mudanca de
// estado do contentor, nunca os pacotes nem as politicas que passam por ele.
package ondemand

import "bindnet/backend/internal/trace"

// reportStart regista o contentor de VPN a arrancar a pedido (ok) ou a falhar
// ao arrancar/responder dentro do prazo (!ok).
func reportStart(name string, ok bool) {
	action, result := "service_start_failed", "failed"
	if ok {
		action, result = "service_started", "ok"
	}
	trace.Report(trace.Event{Channel: "vpn", Action: action, Direction: trace.Local, Result: result, Object: name})
}

// reportStop regista o contentor de VPN a parar por falta de uso.
func reportStop(name string) {
	trace.Report(trace.Event{Channel: "vpn", Action: "service_stopped", Direction: trace.Local, Result: "ok",
		Object: name, Reason: "idle"})
}
