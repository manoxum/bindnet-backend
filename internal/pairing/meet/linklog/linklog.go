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
	At            netip.AddrPort // vazio pela malha
	Name, Version string
	Phone         bool
}

// Event e a linha do rasto de uma ligacao pela internet direta.
func (l Link) Event(action string) trace.Event {
	e := trace.Event{Channel: "p2p", Action: action, Direction: trace.In, Result: "ok", Object: l.Name, DeviceName: l.Name,
		AppVersion: l.Version, Details: map[string]any{"port": int(l.At.Port()), "phone": l.Phone, "mesh": !l.At.IsValid()}}
	if l.At.IsValid() {
		e.IP = l.At.Addr().String()
	}
	return e
}

// way: sem endereco, a ligacao passa por outros nos da malha.
func (l Link) way() string {
	if l.At.IsValid() {
		return "direta (" + l.At.String() + ")"
	}
	return "pela malha"
}

// Opened: abriu-se.
func (l Link) Opened() {
	log.Printf("[backend] ligacao %s com %s", l.way(), l.Name)
	trace.Report(l.Event("connected"))
}

// Ready: provado quem la esta, passa a usar-se.
func Ready(l Link, p model.Pairing) {
	log.Printf("[backend] ligacao %s com %s pronta", l.way(), p.PeerName)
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
		said := &Recorded{ResponseWriter: w}
		next.ServeHTTP(said, r)
		e := l.Event("posted")
		e.Object = r.URL.Path
		if said.Code >= 400 {
			e.Result = "refused"
		}
		trace.Report(e)
	})
}

// Recorded lembra com que codigo se respondeu.
type Recorded struct {
	http.ResponseWriter
	Code int
}

func (s *Recorded) WriteHeader(code int) {
	s.Code = code
	s.ResponseWriter.WriteHeader(code)
}
