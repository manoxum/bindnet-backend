package sealed

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/signing"
)

const (
	// maxIdle ligacoes de sobra por caminho: chegam para uma pagina, e cada uma
	// custa umas dezenas de KB.
	maxIdle = 6
	// maxOpen ligacoes por caminho: os pedidos a mais esperam por uma livre.
	maxOpen = 32
	// idleFor fica abaixo dos 75 s com que o nginx fecha.
	idleFor = 45 * time.Second
	// handshakeWait: sem o TLS pronto neste prazo segue-se pelo caminho seguinte.
	handshakeWait = 5 * time.Second
	maxLines      = 256
)

var (
	// ErrUnopened: a ligacao nao chegou a abrir e nada do pedido saiu.
	ErrUnopened = errors.New("a ligação ao outro Bindnet não abriu")
	// ErrNoCA: sem a CA do outro no nao se sabe quem responde.
	ErrNoCA = errors.New("falta a autoridade de certificados do outro Bindnet; volte a emparelhar")
)

// Opener abre os bytes por onde passa o TLS.
type Opener func(ctx context.Context) (net.Conn, error)

type lineKey struct{ id, way string }

// Lines sao as ligacoes aos outros nos, reaproveitadas entre pedidos: o aperto de
// mao so se paga na primeira vez.
type Lines struct {
	mu     sync.Mutex
	open   map[lineKey]*Line
	modern map[string]bool
}

// To devolve o caminho way ate p, refeito quando a chave ou a CA mudam.
func (l *Lines) To(p model.Pairing, way string, open Opener) (*Line, error) {
	key, source := lineKey{p.ID, way}, p.SharedKey+p.PeerCA
	if knows(p) {
		l.Proved(p.ID)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.open[key]
	if old != nil && old.source == source {
		return old, nil
	}
	roots := x509.NewCertPool()
	if p.SharedKey == "" || !roots.AppendCertsFromPEM([]byte(p.PeerCA)) {
		return nil, ErrNoCA
	}
	if old != nil {
		old.rest()
	}
	if l.open == nil || len(l.open) >= maxLines {
		for _, line := range l.open {
			line.rest()
		}
		l.open = map[lineKey]*Line{}
	}
	made := newLine(l, p, source, roots, open)
	l.open[key] = made
	return made, nil
}

// Proved lembra que o no ja mostrou que conhece este modo: dai em diante nada
// mais fraco dele, ou para ele, se aceita.
func (l *Lines) Proved(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.modern == nil {
		l.modern = map[string]bool{}
	}
	l.modern[id] = true
}

// Known diz se o no ja o mostrou. A versao da assinatura fica guardada na base, e
// quem conhece a segunda conhece este modo: reiniciar nao abre a porta ao antigo.
func (l *Lines) Known(p model.Pairing) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return knows(p) || l.modern[p.ID]
}

// Shown diz se o no ja mostrou o token preso a ligacao desde que o backend arrancou.
func (l *Lines) Shown(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.modern[id]
}

func knows(p model.Pairing) bool { return p.SignatureVersion >= signing.ProtocolVersion }

// Rest fecha as ligacoes paradas (emparelhamentos ou redes que mudaram).
func (l *Lines) Rest() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.open {
		line.rest()
	}
}

func newLine(all *Lines, p model.Pairing, source string, roots *x509.CertPool, open Opener) *Line {
	line := &Line{all: all, id: p.ID, key: p.SharedKey, source: source, open: open, token: signing.Bound(p.ID, p.SharedKey, Certificate())}
	line.config = &tls.Config{
		RootCAs: roots, ServerName: netaddr.DirectDomain, MinVersion: tls.VersionTLS13,
		// Com uma lista vazia de autoridades do outro lado, mostra-se sempre este.
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			mine := identity()
			return &mine, nil
		},
		// Sem retomar sessoes: cada ligacao faz chaves novas e mostra o certificado.
		// Em TLS 1.3 retomar nao poupava nenhuma volta.
	}
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) { return line.Dial(ctx) }
	line.transport, line.lasting = line.pool(dial), line.pool(dial)
	line.lasting.MaxConnsPerHost = 0
	return line
}

func (l *Line) pool(dial func(ctx context.Context, network, address string) (net.Conn, error)) *http.Transport {
	return &http.Transport{
		DialTLSContext:      dial,
		MaxIdleConnsPerHost: maxIdle,
		MaxConnsPerHost:     maxOpen,
		IdleConnTimeout:     idleFor,
		DisableCompression:  true, // o conteudo passa tal como o outro o enviou
		WriteBufferSize:     8 << 10,
		ReadBufferSize:      8 << 10,
	}
}
