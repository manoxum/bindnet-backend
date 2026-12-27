package meshdirect

import (
	"context"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/pairing"
)

// introduceWait: sem outro caminho, espera-se isto pela apresentacao dos agentes.
// Variavel so para os testes.
var introduceWait = 12 * time.Second

type asked struct {
	p    pairing.Pairing
	host string
	url  *url.URL
}

type askedKey struct{}

func askedOf(ctx context.Context) *asked { return ctx.Value(askedKey{}).(*asked) }

// Wrap atende o que os tuneis do nginx deste no entregam para outro no, antes das
// rotas do backend (o ServeMux arranjaria o caminho pedido). A rota nao tem
// sessao: so o nginx deste no conhece o segredo de cada emparelhamento.
func (s *Service) Wrap(next http.Handler) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite:       rewrite,
		Transport:     carrier{s},
		FlushInterval: -1,
		BufferPool:    buffers{},
		ErrorHandler:  failed,
		ModifyResponse: func(r *http.Response) error {
			// O nginx deste no obedeceria ao outro.
			for name := range r.Header {
				if strings.HasPrefix(name, "X-Accel-") {
					delete(r.Header, name)
				}
			}
			return nil
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.RequestURI, tunnels.DirectPath+"/")
		id, target, whole := strings.Cut(rest, "/")
		if !ok || !whole {
			next.ServeHTTP(w, r)
			return
		}
		p, err := s.known(r.Context(), id)
		if err != nil || subtle.ConstantTimeCompare([]byte(pairing.EdgeToken(p.ID, p.SharedKey)), []byte(r.Header.Get(pairing.HeaderEdge))) != 1 {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		requested, err := url.ParseRequestURI("/" + target)
		host := strings.ToLower(strings.TrimSuffix(r.Header.Get(tunnels.HeaderHost), "."))
		if err != nil || host == "" || strings.ContainsAny(host, "/:@ ") {
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), askedKey{}, &asked{p, host, requested})))
	})
}

func rewrite(r *httputil.ProxyRequest) {
	a, out := askedOf(r.In.Context()), r.Out
	out.URL = &url.URL{Scheme: "https", Host: pairing.DirectDomain, Path: a.url.Path, RawPath: a.url.RawPath, RawQuery: a.url.RawQuery, ForceQuery: a.url.ForceQuery}
	for name := range out.Header {
		if name != "X-Bindnet-Relay-To" && (strings.HasPrefix(name, "X-Bindnet-") || strings.HasPrefix(name, "X-Original-")) {
			delete(out.Header, name)
		}
	}
	for _, name := range []string{"X-Forwarded-For", "X-Forwarded-Proto"} {
		if values := r.In.Header[name]; len(values) > 0 {
			out.Header[name] = values
		}
	}
}

// carrier leva os pedidos dos tuneis. Quando nada abriu e os agentes ainda se
// podem encontrar, da-lhes tempo e tenta mais uma vez.
type carrier struct{ *Service }

func (s carrier) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx, a := r.Context(), askedOf(r.Context())
	response, err := s.pairings.Carry(a.p, a.host, r)
	if !errors.Is(err, pairing.ErrUnreachable) || !s.usable(ctx, a.p) || s.Available(ctx, a.p) {
		return response, err
	}
	for end := time.Now().Add(introduceWait); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		if s.Available(ctx, a.p) {
			return s.pairings.Carry(a.p, a.host, r)
		}
	}
	return nil, err
}

func failed(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		return // quem pediu desistiu
	}
	log.Printf("[backend] servico de %s: %v", askedOf(r.Context()).p.PeerName, err)
	message := "a ligação ao outro Bindnet caiu a meio do pedido"
	switch {
	case errors.Is(err, pairing.ErrOld):
		message = pairing.ErrOld.Error()
	case errors.Is(err, pairing.ErrMaybeDone):
		message = pairing.ErrMaybeDone.Error()
	case errors.Is(err, pairing.ErrUnreachable):
		message = "o outro Bindnet não respondeu"
	}
	http.Error(w, message, http.StatusBadGateway)
}

// buffers partilha os blocos de copia entre pedidos: cada um tinha o seu, de 32 KB.
type buffers struct{}

var blocks = sync.Pool{New: func() any { return new([32 << 10]byte) }}

func (buffers) Get() []byte      { return blocks.Get().(*[32 << 10]byte)[:] }
func (buffers) Put(block []byte) { blocks.Put((*[32 << 10]byte)(block)) }
