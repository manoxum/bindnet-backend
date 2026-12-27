// Package meshrelay leva os pedidos da repartilha A->B->C: um par (A) pede a
// este no (B) um servico de outro (C). O nginx entrega aqui o pedido, ja sem o
// TLS de A; este pacote autoriza-o, segue-o ate C com TLS verificado pela CA de
// C e corta-o assim que C, este no ou uma validade lhe poem fim.
//
// Passa por aqui, e nao so pelo nginx, porque o nginx nao fecha uma ligacao ja
// aberta (WebSocket, transferencia) quando o acesso e retirado.
package meshrelay

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/meshtunnel/entrances"
	"bindnet/backend/internal/pairing"
)

// Pairings e o que se pergunta aos emparelhamentos.
type Pairings interface {
	Repass(ctx context.Context, r *http.Request) (pairing.RelayGrant, error)
	RenewRelay(ctx context.Context, grant pairing.RelayGrant) (pairing.RelayGrant, error)
	// Direct leva pedidos ao dono pela internet direta.
	Direct() pairing.Direct
}

// OwnerPath diz por que canais e gateway este no chega ao dono.
type OwnerPath func(ctx context.Context, owner pairing.Pairing) (hops []string, gateway string, err error)

// Relay segue os pedidos repassados e sabe quais estao em curso.
type Relay struct {
	pairings Pairings
	routes   *routes
	proxy    *httputil.ReverseProxy
	mu       sync.Mutex
	active   map[*passage]struct{}
	usage    map[string]Usage
}

// New monta o repasse.
func New(pairings Pairings, path OwnerPath) *Relay {
	s := &Relay{pairings: pairings, routes: &routes{path: path, internet: pairings.Direct, port: "443", byOwner: map[string]*ownerRoute{}}, active: map[*passage]struct{}{}, usage: map[string]Usage{}}
	s.proxy = &httputil.ReverseProxy{
		Rewrite:       rewrite,
		Transport:     s.routes,
		FlushInterval: -1, // som, eventos e registos chegam a A assim que C os envia
		ErrorHandler:  failed,
		ModifyResponse: func(r *http.Response) error {
			// O nginx obedeceria a C e serviria um caminho interno deste no.
			r.Header.Del("X-Accel-Redirect")
			return nil
		},
	}
	return s
}

// Wrap atende os pedidos a repassar antes das rotas do backend: o ServeMux
// arranja o caminho (//, ..) e o servico de C tem de o receber tal como foi
// pedido. A rota nao tem sessao: a protecao e o token do emparelhamento de A e
// as regras de access.Repass.
func (s *Relay) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target, ok := strings.CutPrefix(r.RequestURI, entrances.RelayPath)
		if !ok || !strings.HasPrefix(target, "/") {
			next.ServeHTTP(w, r)
			return
		}
		s.serve(w, r, target)
	})
}

func (s *Relay) serve(w http.ResponseWriter, r *http.Request, target string) {
	grant, err := s.pairings.Repass(r.Context(), r)
	if err != nil {
		var refusal *pairing.RelayRefusal
		if errors.As(err, &refusal) {
			http.Error(w, refusal.Message, refusal.Status)
			return
		}
		log.Printf("[backend] repartilha: %v", err)
		http.Error(w, "não foi possível conferir o acesso", http.StatusServiceUnavailable)
		return
	}
	requested, err := url.ParseRequestURI(target)
	if err != nil {
		http.Error(w, "caminho inválido", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	p := &passage{grant: grant, cancel: cancel, url: requested}
	if !s.enter(p, time.Now()) {
		http.Error(w, "pedidos demais em simultâneo por este Bindnet", http.StatusServiceUnavailable)
		return
	}
	defer s.leave(p)
	s.proxy.ServeHTTP(w, r.WithContext(context.WithValue(ctx, passageKey{}, p)))
}

type passageKey struct{}

func passageOf(ctx context.Context) *passage {
	p, _ := ctx.Value(passageKey{}).(*passage)
	return p
}

// rewrite prepara o pedido a C: nada do que A escreveu nos cabecalhos do Bindnet
// passa, e C fica a saber que o acesso e a favor de A.
func rewrite(r *httputil.ProxyRequest) {
	p := passageOf(r.In.Context())
	out := r.Out
	out.URL = &url.URL{Scheme: "https", Host: p.grant.Host, Path: p.url.Path, RawPath: p.url.RawPath, RawQuery: p.url.RawQuery, ForceQuery: p.url.ForceQuery}
	out.Host = p.grant.Host
	for name := range out.Header {
		if strings.HasPrefix(name, "X-Bindnet-") || strings.HasPrefix(name, "X-Original-") {
			delete(out.Header, name)
		}
	}
	if forwarded := r.In.Header["X-Forwarded-For"]; len(forwarded) > 0 {
		out.Header["X-Forwarded-For"] = forwarded
	}
	out.Header.Set("X-Forwarded-Proto", "https")
	out.Header.Set(pairing.HeaderToken, pairing.Token(p.grant.Owner.ID, p.grant.Owner.SharedKey))
	out.Header.Set(pairing.HeaderRelayFor, p.grant.To.PeerFingerprint)
}

func failed(w http.ResponseWriter, r *http.Request, err error) {
	if p := passageOf(r.Context()); p != nil && p.cut.Load() {
		http.Error(w, "o acesso a este serviço foi retirado", http.StatusForbidden)
		return
	}
	if r.Context().Err() == nil {
		log.Printf("[backend] repartilha: o dono do serviço não respondeu: %v", err)
	}
	http.Error(w, "o Bindnet dono do serviço não respondeu", http.StatusBadGateway)
}
