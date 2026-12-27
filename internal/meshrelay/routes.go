package meshrelay

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing"
)

// pathTTL: procurar os canais le a base e os sites do nginx; repeti-lo a cada
// pedido atrasaria todos. Uma mudanca no emparelhamento refaz logo.
const pathTTL = 10 * time.Second

// routes leva cada pedido ao dono do servico, com ligacoes reaproveitadas por
// dono: o salto a mais so paga o aperto de mao TLS na primeira vez.
type routes struct {
	path     OwnerPath
	internet func() pairing.Direct
	port     string
	mu       sync.Mutex
	byOwner  map[string]*ownerRoute
}

type ownerRoute struct {
	source    string
	checkedAt time.Time
	key       string
	direct    *http.Transport
	gateway   *http.Transport
	gatewayAt string
	mu        sync.Mutex
	hops      []string
	resting   map[string]time.Time
}

// RoundTrip tenta os canais na rede, a internet direta e o gateway do dono. So
// passa ao seguinte o pedido que nao chegou a sair: o corpo so se le uma vez.
func (t *routes) RoundTrip(r *http.Request) (*http.Response, error) {
	p := passageOf(r.Context())
	route, err := t.of(r.Context(), p.grant.Owner)
	if err != nil {
		return nil, err
	}
	if len(route.hops) > 0 {
		response, err := route.direct.RoundTrip(replayable(r))
		if err == nil || !errors.Is(err, errUnreachable) {
			return response, err
		}
	}
	named := replayable(r)
	named.Header.Set("X-Bindnet-Host", p.grant.Host)
	response, err := t.internet().RoundTrip(p.grant.Owner, named)
	if err == nil || !errors.Is(err, pairing.ErrNoDirect) {
		return response, err
	}
	if route.gatewayAt == "" {
		return nil, errUnreachable
	}
	// O Pangolin encaminha pelo Host do seu recurso: o nome segue a parte.
	out := r.Clone(r.Context())
	out.URL.Host = route.gatewayAt
	out.Host = route.gatewayAt
	out.Header.Set("X-Bindnet-Host", p.grant.Host)
	return route.gateway.RoundTrip(out)
}

// replayable copia o pedido sem deixar fechar o corpo quando a tentativa falha:
// o caminho seguinte ainda o vai ler.
func replayable(r *http.Request) *http.Request {
	out := r.Clone(r.Context())
	if r.Body != nil && r.Body != http.NoBody {
		out.Body = io.NopCloser(r.Body)
	}
	return out
}

// of devolve as ligacoes ao dono, refeitas quando os canais ou a CA mudam.
func (t *routes) of(ctx context.Context, owner pairing.Pairing) (*ownerRoute, error) {
	source := strings.Join(append(slices.Clone(owner.Channels), owner.ManualChannels...), ",") + "|" + owner.PeerGateway + "|" + owner.PeerCA
	t.mu.Lock()
	defer t.mu.Unlock()
	old := t.byOwner[owner.ID]
	if old != nil && old.source == source && time.Since(old.checkedAt) < pathTTL {
		return old, nil
	}
	hops, gateway, err := t.path(ctx, owner)
	if err != nil {
		return nil, err
	}
	key := strings.Join(hops, ",") + "|" + gateway + "|" + owner.PeerCA
	if old != nil && old.key == key {
		old.source, old.checkedAt = source, time.Now()
		return old, nil
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(owner.PeerCA)) {
		return nil, errors.New("sem a CA do dono do serviço não se confirma quem responde")
	}
	route := &ownerRoute{source: source, checkedAt: time.Now(), key: key, hops: hops, resting: map[string]time.Time{}, gatewayAt: strings.TrimPrefix(gateway, "https://")}
	// O nome conferido no certificado e o do servico pedido (URL.Host).
	config := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12, ClientSessionCache: tls.NewLRUClientSessionCache(32)}
	route.direct = transport()
	route.direct.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return route.dial(ctx, config, address, t.port)
	}
	route.gateway = transport() // certificado publico: as CAs do sistema
	route.gateway.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if old != nil {
		old.direct.CloseIdleConnections()
		old.gateway.CloseIdleConnections()
	}
	t.byOwner[owner.ID] = route
	return route, nil
}
