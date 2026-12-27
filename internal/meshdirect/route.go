package meshdirect

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
)

// handshakeWait: sem o TLS pronto neste prazo segue-se pelo caminho seguinte.
const handshakeWait = 5 * time.Second

// route sao as ligacoes a um no, reaproveitadas entre pedidos.
type route struct {
	keys      agentlink.Keys
	source    string
	config    *tls.Config
	transport *http.Transport
}

func newRoute(p pairing.Pairing) (*route, error) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(p.PeerCA)) {
		return nil, errors.New("a CA do outro Bindnet não é válida")
	}
	r := &route{keys: agentlink.KeysOf(p.SharedKey), source: p.SharedKey + p.PeerCA, config: &tls.Config{
		RootCAs: roots, ServerName: pairing.DirectDomain, MinVersion: tls.VersionTLS13, ClientSessionCache: tls.NewLRUClientSessionCache(4),
	}}
	r.transport = &http.Transport{
		DialTLSContext:      func(ctx context.Context, _, _ string) (net.Conn, error) { return r.dial(ctx) },
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second, // abaixo dos 75 s com que o nginx fecha
		DisableCompression:  true,             // o conteudo passa tal como o outro o enviou
	}
	return r, nil
}

func (r *route) dial(ctx context.Context) (net.Conn, error) {
	conn, err := agentlink.Open(ctx, r.keys)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", pairing.ErrNoDirect, err)
	}
	secure := tls.Client(conn, r.config)
	wait, cancel := context.WithTimeout(ctx, handshakeWait)
	defer cancel()
	if err := secure.HandshakeContext(wait); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: %w", pairing.ErrNoDirect, err)
	}
	return secure, nil
}

// routeTo devolve as ligacoes a um no, refeitas quando a chave ou a CA mudam.
func (s *Service) routeTo(ctx context.Context, p pairing.Pairing) (*route, error) {
	if !s.Available(ctx, p) {
		return nil, pairing.ErrNoDirect
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.routes[p.ID]
	if old != nil && old.source == p.SharedKey+p.PeerCA {
		return old, nil
	}
	made, err := newRoute(p)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", pairing.ErrNoDirect, err)
	}
	if old != nil {
		old.transport.CloseIdleConnections()
	}
	s.routes[p.ID] = made
	return made, nil
}

// RoundTrip envia um pedido ao canal direto do no. O corpo so se le depois de
// haver ligacao, mas fecha-se sempre: quem quiser repetir guarda-o.
func (s *Service) RoundTrip(p pairing.Pairing, r *http.Request) (*http.Response, error) {
	route, err := s.routeTo(r.Context(), p)
	if err != nil {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, err
	}
	out := r.Clone(r.Context())
	out.URL.Scheme, out.URL.Host, out.Host = "https", pairing.DirectDomain, pairing.DirectDomain
	return route.transport.RoundTrip(out)
}

// Dial abre uma ligacao TLS so para quem a pede.
func (s *Service) Dial(ctx context.Context, p pairing.Pairing) (net.Conn, error) {
	route, err := s.routeTo(ctx, p)
	if err != nil {
		return nil, err
	}
	return route.dial(ctx)
}
