// Package ways da os caminhos ate outro no emparelhado, sempre pela mesma ordem
// (rede local, internet direta, gateway) e sempre cifrados de ponta a ponta (ver
// sealed): a API entre nos, os ficheiros, as pastas e os servicos passam por aqui.
package ways

import (
	"context"
	"database/sql"
	"iter"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/sealed"
)

// Ways guarda as ligacoes abertas e o que se sabe de cada caminho.
type Ways struct {
	DB *sql.DB
	// Internet abre um fio de bytes pela internet direta; nil sem ela.
	Internet func(ctx context.Context, p model.Pairing) (net.Conn, error)
	// SealedPort e a porta TLS do canal direto; vazia, a do nginx. So os testes a mudam.
	SealedPort string
	Lines      sealed.Lines
	LAN        reach.Memory

	mu       sync.Mutex
	accepted map[string][]string
	readAt   time.Time
	usedAt   time.Time // ultimo pedido a um servico (ver Watch)
	network  string
}

// Path e um caminho ate a API e aos servicos do outro no.
type Path struct {
	Base   string
	Medium string
	Over   http.RoundTripper
	line   *sealed.Line
	missed func()
}

// Missed lembra que por aqui nao houve resposta: por um bocado, fica para o fim.
func (p Path) Missed() {
	if p.missed != nil {
		p.missed()
	}
}

// Dial abre uma ligacao so para quem a pede.
func (p Path) Dial(ctx context.Context) (net.Conn, error) { return p.line.Dial(ctx) }

const base = "https://" + netaddr.DirectDomain + "/_bindnet/pairing"

// watched avisa quando o caminho serviu.
type watched struct {
	*sealed.Line
	worked func()
}

func (w watched) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := w.Line.RoundTrip(r)
	if err == nil {
		w.worked()
	}
	return response, err
}

// Paths da os caminhos a medida que sao precisos; allow escolhe os meios (nil,
// todos). Os enderecos da rede local tentam-se ao mesmo tempo e so vem os que
// aceitam ligacoes; os que falharam ha pouco so se tentam outra vez se nada mais
// servir. Sem a CA do outro no nao ha nenhum: nao se saberia quem responde.
func (w *Ways) Paths(ctx context.Context, p model.Pairing, allow func(medium string) bool) iter.Seq[Path] {
	return func(yield func(Path) bool) {
		if p.Mobile || p.PeerCA == "" || p.SharedKey == "" {
			return
		}
		ok := func(medium string) bool { return allow == nil || allow(medium) }
		give := func(line *sealed.Line, err error, medium string, worked, missed func()) bool {
			return err != nil || yield(Path{Base: base, Medium: medium, Over: watched{line, worked}, line: line, missed: missed})
		}
		var lan, gateways []string
		for _, channel := range netaddr.Ordered(p) {
			if strings.HasPrefix(channel, "https://") {
				gateways = append(gateways, channel)
			} else {
				lan = append(lan, channel)
			}
		}
		fresh, resting := w.LAN.Split(lan)
		local := func(list []string) bool {
			if !ok(media.Network) {
				return true
			}
			for channel := range w.LAN.Open(ctx, list, func(channel string) string { return (&url.URL{Scheme: "https", Host: w.address(channel)}).String() }) {
				line, err := w.lan(p, channel)
				if !give(line, err, media.Network, func() { w.LAN.Worked(channel) }, func() { w.LAN.Miss(channel) }) {
					return false
				}
			}
			return true
		}
		nothing := func() {}
		if !local(fresh) {
			return
		}
		if ok(media.P2P) {
			if line, err := w.internet(p); !give(line, err, media.P2P, nothing, nothing) {
				return
			}
		}
		for _, channel := range gateways {
			if !ok(media.Gateway) {
				break
			}
			if line, err := w.gateway(p, channel); !give(line, err, media.Gateway, nothing, nothing) {
				return
			}
		}
		local(resting)
	}
}
