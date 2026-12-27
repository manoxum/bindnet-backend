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
	"time"

	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/pairing"
)

// noGatewayWait: sem outro caminho a seguir, espera-se isto pela apresentacao.
const noGatewayWait = 12 * time.Second

type asked struct {
	p       pairing.Pairing
	url     *url.URL
	gateway bool // ha gateway para onde passar
	sent    bool // a rede local pode ja ter entregado o pedido
}

type askedKey struct{}

func askedOf(ctx context.Context) *asked { return ctx.Value(askedKey{}).(*asked) }

// Wrap atende o que os tuneis do nginx entregam para a internet direta, antes
// das rotas do backend (o ServeMux arranjaria o caminho pedido). A rota nao tem
// sessao: so o nginx deste no conhece o token de cada emparelhamento.
func (s *Service) Wrap(next http.Handler) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite:       rewrite,
		Transport:     patient{s},
		FlushInterval: -1,
		ErrorHandler:  failed,
		ModifyResponse: func(r *http.Response) error {
			// O nginx deste no obedeceria ao outro.
			for name := range r.Header {
				if strings.HasPrefix(name, "X-Accel-") || strings.EqualFold(name, tunnels.HeaderUnsent) {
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
		p, err := s.pairings.LiveByID(r.Context(), id)
		if err != nil || subtle.ConstantTimeCompare([]byte(pairing.Token(p.ID, p.SharedKey)), []byte(r.Header.Get(pairing.HeaderToken))) != 1 {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		requested, err := url.ParseRequestURI("/" + target)
		if err != nil {
			http.Error(w, "caminho inválido", http.StatusBadRequest)
			return
		}
		a := &asked{p: p, url: requested, gateway: r.Header.Get(tunnels.HeaderNext) != "", sent: strings.ContainsAny(r.Header.Get(tunnels.HeaderSent), "0123456789")}
		if a.sent && !repeatable(r.Method) {
			http.Error(w, "a ligação caiu a meio e o pedido pode já ter sido feito; confirme antes de repetir", http.StatusBadGateway)
			return
		}
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), askedKey{}, a)))
	})
}

// repeatable: os mesmos metodos que o nginx aceita repetir.
func repeatable(method string) bool {
	return method != http.MethodPost && method != http.MethodPatch && method != "LOCK"
}

func rewrite(r *httputil.ProxyRequest) {
	a, out := askedOf(r.In.Context()), r.Out
	out.URL = &url.URL{Scheme: "https", Host: pairing.DirectDomain, Path: a.url.Path, RawPath: a.url.RawPath, RawQuery: a.url.RawQuery, ForceQuery: a.url.ForceQuery}
	for name := range out.Header {
		switch {
		case name == "X-Bindnet-Pairing" || name == "X-Bindnet-Host" || name == "X-Bindnet-Relay-To":
		case strings.HasPrefix(name, "X-Bindnet-") || strings.HasPrefix(name, "X-Original-"):
			delete(out.Header, name)
		}
	}
	for _, name := range []string{"X-Forwarded-For", "X-Forwarded-Proto"} {
		if values := r.In.Header[name]; len(values) > 0 {
			out.Header[name] = values
		}
	}
}

// patient leva os pedidos dos tuneis: sem gateway a seguir, da tempo a apresentacao.
type patient struct{ *Service }

func (s patient) RoundTrip(r *http.Request) (*http.Response, error) {
	a := askedOf(r.Context())
	for end := time.Now().Add(noGatewayWait); !a.gateway && s.usable(r.Context(), a.p) && !s.Available(r.Context(), a.p) && time.Now().Before(end); {
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return s.Service.RoundTrip(a.p, r)
}

// failed decide o que segue: o gateway, quando o pedido nao saiu ou se pode
// repetir; senao, um erro que diz a verdade.
func failed(w http.ResponseWriter, r *http.Request, err error) {
	a := askedOf(r.Context())
	unsent := errors.Is(err, pairing.ErrNoDirect)
	if r.Context().Err() != nil {
		return // quem pediu desistiu
	}
	if !unsent {
		log.Printf("[backend] internet direta com %s: %v", a.p.PeerName, err)
	}
	switch {
	case a.gateway && (unsent || repeatable(r.Method)):
		w.Header().Set(tunnels.HeaderUnsent, "yes")
		w.Header().Set("X-Accel-Redirect", tunnels.GatewayLocation)
	case unsent:
		http.Error(w, "o outro Bindnet não respondeu", http.StatusBadGateway)
	default:
		http.Error(w, "a ligação ao outro Bindnet caiu a meio do pedido", http.StatusBadGateway)
	}
}
