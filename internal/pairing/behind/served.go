package behind

import (
	"context"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
)

const (
	apiPrefix  = "/_bindnet/pairing"
	checkEvery = 20 * time.Second
	checkWait  = 8 * time.Second
)

// steps sao os unicos pedidos que o anuncio atende: os de um emparelhamento por
// concluir, que qualquer vizinho da rede local ja pode fazer ao nginx.
var steps = regexp.MustCompile(`^(GET /identity|POST /inbox|GET /[0-9a-f-]{36}/status|POST /[0-9a-f-]{36}/(accept|confirm|decline|cancel|revoke))$`)

// serve atende, pela ligacao que este no abriu a address, o que o outro lado pede. O
// endereco de quem pede e o que este no marcou: nenhum cabecalho o pode mudar.
// only, se nao for vazio, e o unico emparelhamento de que se fala por ali; sem address
// (pela internet) o pedido conta como vindo do gateway.
func (s *Behind) serve(ctx context.Context, conn net.Conn, address, only string) {
	Serve(ctx, conn, s.Steps(address, only))
}

// Steps atende so os passos de um emparelhamento (ver serve).
func (s *Behind) Steps(address, only string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ok := strings.CutPrefix(r.URL.Path, apiPrefix)
		if !ok || !steps.MatchString(r.Method+" "+path) || only != "" && path != "/identity" && !strings.HasPrefix(path, "/"+only+"/") {
			http.NotFound(w, r)
			return
		}
		s.Forward(w, r, path, address)
	})
}

// Forward entrega o pedido a API entre nos deste backend, marcado como vindo de address.
func (s *Behind) Forward(w http.ResponseWriter, r *http.Request, path, address string) {
	inner := r.Clone(node.ByOpened(r.Context()))
	inner.URL.Path, inner.URL.RawPath = "/api/mesh/pairing"+path, ""
	inner.Header.Set("X-Bindnet-Channel", "direct")
	if address == "" {
		inner.Header.Set("X-Bindnet-Channel", "gateway")
	}
	inner.Header.Set("X-Forwarded-For", address)
	inner.Header.Del("X-Original-Port")
	s.api.ServeHTTP(w, inner)
}

// Serve atende os pedidos de uma so ligacao ate ela fechar.
func Serve(ctx context.Context, conn net.Conn, handler http.Handler) {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: checkWait, IdleTimeout: 3 * checkEvery, MaxHeaderBytes: 16 << 10}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = server.Serve(newSingle(conn))
}

// single entrega uma ligacao so e acaba quando ela fecha.
type single struct {
	conn   net.Conn
	once   sync.Once
	given  bool
	closed chan struct{}
}

func newSingle(conn net.Conn) *single { return &single{conn: conn, closed: make(chan struct{})} }

func (l *single) Accept() (net.Conn, error) {
	if !l.given {
		l.given = true
		return closing{l.conn, l}, nil
	}
	<-l.closed
	return nil, errors.New("a ligação acabou")
}
func (l *single) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *single) Addr() net.Addr { return l.conn.LocalAddr() }

type closing struct {
	net.Conn
	from *single
}

func (c closing) Close() error {
	_ = c.from.Close()
	return c.Conn.Close()
}

// watch pergunta de vez em quando ao no anunciado quem e: sem resposta, ou com outra
// identidade, a ligacao acaba. Tambem acaba quando ja nao e precisa.
func (s *Behind) watch(link *reverse.Link, needed func(context.Context) bool) {
	defer link.End(&s.Ways.Reverse)
	for {
		if !needed(context.Background()) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), checkWait)
		var who protocol.IdentityMessage
		err := protocol.CallBase(ctx, link, netaddr.Base(link.Name(), s.PanelPort), http.MethodGet, "/identity", nil, model.Pairing{}, &who)
		cancel()
		if err != nil || who.Fingerprint != link.Fingerprint {
			return
		}
		select {
		case <-link.Done():
			return
		case <-time.After(checkEvery):
		}
	}
}
