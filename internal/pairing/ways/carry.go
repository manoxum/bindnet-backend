package ways

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/signing"
)

var (
	// ErrUnreachable: nenhum caminho abriu e nada do pedido chegou a sair.
	ErrUnreachable = errors.New("nenhum caminho até ao outro Bindnet abriu")
	// ErrMaybeDone: o pedido saiu e a resposta nao chegou. O outro no pode te-lo
	// feito, por isso nao se repete por outro caminho.
	ErrMaybeDone = errors.New("a ligação caiu depois de o pedido sair e o outro Bindnet pode já o ter feito; confirme antes de repetir")
)

// headerHost diz ao canal direto do outro no o servico pedido.
const headerHost = "X-Bindnet-Host"

// Carry leva um pedido ao servico host de p, pelo primeiro caminho que abrir. So
// passa ao seguinte o que nao chegou a sair, ou o que se pode repetir: o corpo so
// se le uma vez. O resto de r (caminho, cabecalhos) segue como veio.
func (w *Ways) Carry(p model.Pairing, host string, r *http.Request) (*http.Response, error) {
	ctx := r.Context()
	w.used(time.Now())
	if p.PeerCA == "" {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, sealed.ErrNoCA)
	}
	allow, err := w.accepts(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	last := ErrUnreachable
	for path := range w.Paths(ctx, p, allow) {
		var sent protocol.Sent
		response, err := path.serve(ctx, &sent, host, r)
		if err == nil {
			return response, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		path.Missed()
		if sent.Maybe() && !repeatable(r) {
			return nil, fmt.Errorf("%w (%w)", ErrMaybeDone, err)
		}
		if !errors.Is(last, ErrOld) { // o que o utilizador pode resolver diz-se primeiro
			last = fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
	}
	return nil, last
}

// repeatable: repetir da o mesmo, e nao ha corpo que ja se tenha lido.
func repeatable(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodPatch, "LOCK":
		return false
	}
	return r.Body == nil || r.Body == http.NoBody
}

func (path Path) serve(ctx context.Context, sent *protocol.Sent, host string, r *http.Request) (*http.Response, error) {
	modern := true
	if path.Medium == media.Network {
		var err error
		if modern, err = path.line.Modern(ctx); err != nil {
			return nil, err
		}
	}
	out := r.Clone(sent.Watch(ctx))
	if r.Body != nil && r.Body != http.NoBody {
		out.Body = io.NopCloser(r.Body) // o caminho seguinte ainda o pode vir a ler
	}
	out.RequestURI = ""
	out.Header.Set(headerHost, host)
	if modern {
		return path.Over.RoundTrip(out)
	}
	// Um no antigo atende cada servico no site dele; o que repassa, no canal direto.
	if r.Header.Get(signing.HeaderRelayTo) == "" {
		out.Header.Del(headerHost)
	} else {
		host = netaddr.DirectDomain
	}
	out.URL.Scheme, out.URL.Host, out.Host = "https", host, host
	return path.line.Legacy(out)
}

// Modern diz se p confere os tokens presos a ligacao; so vale sem erro.
func (w *Ways) Modern(ctx context.Context, p model.Pairing) (bool, error) {
	if w.Lines.Known(p) {
		return true, nil
	}
	last := ErrUnreachable
	for path := range w.Paths(ctx, p, nil) {
		modern, err := path.line.Modern(ctx)
		if err == nil {
			return modern, nil
		}
		last = err
	}
	return false, last
}

// Path e um caminho ate a API e aos servicos do outro no.
type Path struct {
	Base   string
	Medium string
	Over   http.RoundTripper
	// Opened: por uma ligacao que o outro no abriu ate este.
	Opened bool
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
