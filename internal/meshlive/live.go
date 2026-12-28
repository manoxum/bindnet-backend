// Package meshlive leva a um servico deste no os pedidos que ficam abertos
// (WebSocket, eventos) de um no ou celular emparelhado, e corta-os mal o acesso acaba.
//
// Os outros pedidos vao direitos do nginx ao servico. Estes passam por aqui porque o nginx
// nao fecha uma ligacao aberta quando se retira o servico, o meio ou o emparelhamento.
package meshlive

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/meshtunnel/entrances"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/platform/config"
)

// Edge e o nginx deste no, com todos os sites. Variavel so para os testes.
var Edge = config.EdgeAddress()

const maxPerPeer = 256 // ligacoes abertas de um par
type Pairings interface {
	Admit(ctx context.Context, r *http.Request) (pairing.Held, bool)
	Holds(ctx context.Context, h pairing.Held) (bool, error)
}

type passage struct {
	held   pairing.Held
	target *url.URL
	cancel context.CancelFunc
	cut    atomic.Bool
	told   bool // ainda se foi a tempo de responder que foi retirado
}

type passageKey struct{}

func passageOf(ctx context.Context) *passage { return ctx.Value(passageKey{}).(*passage) }

// Live segue as ligacoes abertas.
type Live struct {
	pairings Pairings
	proxy    *httputil.ReverseProxy
	mu       sync.Mutex
	open     map[*passage]struct{}
}

// New monta-o.
func New(pairings Pairings) *Live {
	l := &Live{pairings: pairings, open: map[*passage]struct{}{}}
	l.proxy = &httputil.ReverseProxy{Rewrite: rewrite, Transport: toEdge(), FlushInterval: -1, ErrorHandler: failed}
	return l
}

// toEdge liga ao nginx deste no, que escolhe o site pelo nome pedido. Como nele
// proprio (ver entrances), o certificado nao se confere: e o deste computador, e pode
// ser um que o dono ali pos.
func toEdge() *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			_, port, _ := net.SplitHostPort(address)
			host, tlsPort, _ := net.SplitHostPort(Edge)
			if port == "443" {
				port = tlsPort
			}
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, net.JoinHostPort(host, port))
		},
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		TLSHandshakeTimeout: 5 * time.Second,
		MaxIdleConnsPerHost: 1,
		IdleConnTimeout:     30 * time.Second,
		DisableCompression:  true,
	}
}

// Wrap atende-os antes das rotas do backend: o ServeMux arranjaria o caminho pedido.
// So o nginx deste no aqui chega (entrances.OpenPath e interno), e e ele que diz por
// onde o pedido entrou.
func (l *Live) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.RequestURI, entrances.OpenPath)
		if !ok || !strings.HasPrefix(rest, "/") {
			next.ServeHTTP(w, r)
			return
		}
		held, ok := l.pairings.Admit(r.Context(), r)
		if !ok || held.ID == "" {
			http.Error(w, "pedido não autorizado", http.StatusForbidden)
			return
		}
		target, err := url.ParseRequestURI(rest)
		if err != nil {
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		target.Scheme, target.Host = "https", held.Host
		if strings.HasPrefix(r.Header.Get(entrances.HeaderOrigin), "http://") {
			target.Scheme = "http"
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		p := &passage{held: held, target: target, cancel: cancel}
		if !l.enter(p) {
			http.Error(w, "ligações abertas a mais por este Bindnet", http.StatusServiceUnavailable)
			return
		}
		defer l.leave(p)
		// Retirado entre a autorizacao e o registo: o corte ainda nao a via.
		if holds, err := l.pairings.Holds(ctx, held); err == nil && !holds {
			http.Error(w, "o acesso a este serviço foi retirado", http.StatusForbidden)
			return
		}
		l.proxy.ServeHTTP(whole{w, ctx}, r.WithContext(context.WithValue(ctx, passageKey{}, p)))
		if p.cut.Load() && !p.told { // sem isto uma resposta a meio podia parecer completa
			panic(http.ErrAbortHandler)
		}
	})
}

func rewrite(r *httputil.ProxyRequest) {
	p, out := passageOf(r.In.Context()), r.Out
	out.URL, out.Host = p.target, p.target.Host
	for name := range out.Header {
		if strings.HasPrefix(name, "X-Bindnet-") || strings.HasPrefix(name, "X-Original-") {
			delete(out.Header, name)
		}
	}
	out.Header["X-Forwarded-For"] = r.In.Header["X-Forwarded-For"]
	out.Header.Set("X-Forwarded-Proto", "https")
}

func failed(w http.ResponseWriter, r *http.Request, err error) {
	p := passageOf(r.Context())
	switch {
	case p.cut.Load():
		p.told = true
		http.Error(w, "o acesso a este serviço foi retirado", http.StatusForbidden)
	case r.Context().Err() == nil:
		log.Printf("[backend] servico pedido por outro no: o nginx nao respondeu: %v", err)
		http.Error(w, "o serviço não respondeu", http.StatusBadGateway)
	}
}
