package sealed

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/signing"
)

const (
	// readyPath responde 204 num no que confere os tokens presos a ligacao.
	readyPath = "/_bindnet/sealed"
	// oldFor: quanto vale saber que o outro no e antigo; pode ser atualizado.
	oldFor    = time.Minute
	readyWait = 5 * time.Second
)

// Line e um caminho ate um no.
type Line struct {
	all       *Lines
	id, key   string
	source    string
	token     string
	open      Opener
	config    *tls.Config
	transport *http.Transport
	// lasting leva o que muda de protocolo (WebSocket): fica aberto horas, e contado com
	// os outros deixava-os a espera.
	lasting *http.Transport

	mu     sync.Mutex
	old    time.Time       // quando se soube que o outro no e antigo
	legacy *http.Transport // ligacoes a um no antigo, pelo nome de cada servico
}

func (l *Line) rest() {
	l.transport.CloseIdleConnections()
	l.lasting.CloseIdleConnections()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.legacy != nil {
		l.legacy.CloseIdleConnections()
	}
}

// Dial abre TLS com o canal direto do outro no, so para quem o pede.
func (l *Line) Dial(ctx context.Context) (net.Conn, error) { return l.dial(ctx, l.config) }

func (l *Line) dial(ctx context.Context, config *tls.Config) (net.Conn, error) {
	conn, err := l.open(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnopened, err)
	}
	secure := tls.Client(conn, config)
	wait, cancel := context.WithTimeout(ctx, handshakeWait)
	defer cancel()
	if err := secure.HandshakeContext(wait); err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: %w", ErrUnopened, err)
	}
	return secure, nil
}

// RoundTrip envia um pedido ao canal direto do no, com o token desta ligacao. Uma
// recusa so sai daqui marcada como final se trouxer a prova de que o e.
func (l *Line) RoundTrip(r *http.Request) (*http.Response, error) {
	out := r.Clone(r.Context())
	out.URL.Scheme, out.URL.Host, out.Host = "https", netaddr.DirectDomain, netaddr.DirectDomain
	out.Header.Del(signing.HeaderToken) // o fixo nunca sai por aqui
	out.Header.Set(signing.HeaderBound, l.token)
	out.Header.Set(signing.HeaderChallenge, signing.NewChallenge())
	over := l.transport
	if out.Header.Get("Upgrade") != "" {
		over = l.lasting
	}
	response, err := over.RoundTrip(out)
	if err == nil {
		signing.SettleRefusal(response, out.Header, l.id, l.key)
	}
	return response, err
}

// Modern diz se o outro no confere os tokens presos a ligacao. A resposta vem por
// dentro do TLS conferido: ninguem pelo caminho o pode fazer passar por antigo.
func (l *Line) Modern(ctx context.Context) (bool, error) {
	if l.all.Known(model.Pairing{ID: l.id}) {
		return true, nil
	}
	l.mu.Lock()
	old := time.Since(l.old) < oldFor
	l.mu.Unlock()
	if old {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, readyWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+netaddr.DirectDomain+readyPath, nil)
	if err != nil {
		return false, err
	}
	response, err := l.transport.RoundTrip(request)
	if err != nil {
		return false, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	response.Body.Close()
	if response.StatusCode == http.StatusNoContent {
		l.all.Proved(l.id)
		return true, nil
	}
	if response.StatusCode >= 500 {
		return false, errors.New("o outro Bindnet não respondeu bem")
	}
	l.mu.Lock()
	l.old = time.Now()
	l.mu.Unlock()
	return false, nil
}

// Legacy envia um pedido a um no antigo: o mesmo TLS, conferido com a mesma CA,
// ao site do servico (o nome vai em r.URL.Host) e com o token fixo, que so ele le.
func (l *Line) Legacy(r *http.Request) (*http.Response, error) {
	l.mu.Lock()
	if l.legacy == nil {
		l.legacy = l.pool(func(ctx context.Context, _, address string) (net.Conn, error) {
			config := l.config.Clone()
			config.ServerName = strings.TrimSuffix(address, ":443")
			return l.dial(ctx, config)
		})
	}
	legacy := l.legacy
	l.mu.Unlock()
	r.Header.Del(signing.HeaderBound)
	r.Header.Set(signing.HeaderToken, signing.Token(l.id, l.key))
	return legacy.RoundTrip(r)
}
