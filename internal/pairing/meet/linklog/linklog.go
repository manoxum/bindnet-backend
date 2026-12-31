// Package linklog regista as ligacoes da internet direta no rasto e no diario.
package linklog

import (
	"log"
	"net/http"
	"net/netip"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/trace"
)

// Link e quem esta do outro lado de uma ligacao.
type Link struct {
	At            netip.AddrPort
	Name, Version string
	Phone         bool
}

// Event e a linha do rasto de uma ligacao pela internet direta.
func (l Link) Event(action string) trace.Event {
	return trace.Event{Channel: "p2p", Action: action, Direction: trace.In, Result: "ok", Object: l.Name,
		DeviceName: l.Name, IP: l.At.Addr().String(), AppVersion: l.Version,
		Details: map[string]any{"port": int(l.At.Port()), "phone": l.Phone}}
}

// Opened: abriu-se.
func (l Link) Opened() {
	log.Printf("[backend] ligacao direta com %s em %s", l.Name, l.At)
	trace.Report(l.Event("connected"))
}

// Ready: provado quem la esta, passa a usar-se.
func Ready(l Link, p model.Pairing) {
	log.Printf("[backend] internet direta com %s pronta", p.PeerName)
	e := l.Event("linked")
	e.PairingID = p.ID
	trace.Report(e)
}

// Traced regista o que se entrega por uma ligacao direta, que nao passa pelas
// rotas do backend. Os GET passam intactos: viram tunel.
func Traced(l Link, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		said := &recorded{ResponseWriter: w}
		next.ServeHTTP(said, r)
		e := l.Event("posted")
		e.Object = r.URL.Path
		if said.code >= 400 {
			e.Result = "refused"
		}
		trace.Report(e)
	})
}

type recorded struct {
	http.ResponseWriter
	code int
}

func (s *recorded) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}
