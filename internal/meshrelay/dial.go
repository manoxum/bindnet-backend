package meshrelay

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"time"
)

const (
	dialTimeout = 3 * time.Second
	// restTime e quanto um canal que falhou fica para o fim da fila.
	restTime = 30 * time.Second
)

// errUnreachable: nenhum canal direto abriu; nada do pedido chegou a sair.
var errUnreachable = errors.New("nenhum canal direto do dono abriu")

func transport() *http.Transport {
	return &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second, // abaixo dos 75 s com que o nginx fecha
		DisableCompression:  true,             // o conteudo passa tal como C o enviou
	}
}

// dial abre TLS com o primeiro canal que prove ser o dono: um IP que mudou de
// computador falha no certificado e passa ao seguinte.
func (o *ownerRoute) dial(ctx context.Context, config *tls.Config, address, port string) (net.Conn, error) {
	name, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	config = config.Clone()
	config.ServerName = name
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: dialTimeout}, Config: config}
	last := errors.New("sem canais")
	for _, hop := range o.order(time.Now()) {
		attempt, cancel := context.WithTimeout(ctx, dialTimeout)
		conn, err := dialer.DialContext(attempt, "tcp", net.JoinHostPort(hop, port))
		cancel()
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		o.rest(hop)
		last = err
	}
	return nil, errors.Join(errUnreachable, last)
}

// order poe no fim os canais que falharam ha pouco.
func (o *ownerRoute) order(now time.Time) []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var good, bad []string
	for _, hop := range o.hops {
		if now.Before(o.resting[hop]) {
			bad = append(bad, hop)
		} else {
			good = append(good, hop)
		}
	}
	return append(good, bad...)
}

func (o *ownerRoute) rest(hop string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.resting[hop] = time.Now().Add(restTime)
}
