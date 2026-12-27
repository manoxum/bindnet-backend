package edge

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/meshrelay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/ways"
)

// consent faz de emparelhamentos de B: um repasse, que se pode retirar.
type consent struct {
	ways.Ways
	withdrawn atomic.Bool
	owner     pairing.Pairing
}

// holds: o pedido traz o token do emparelhamento id, preso ao certificado que o
// nginx viu nesta ligacao TLS 1.3.
func holds(r *http.Request, id string) bool {
	certificate := signing.ClientCertificate(r.Header.Get(signing.HeaderClientCertificate))
	return signing.HoldsBound(id, key, r.Header.Get(pairing.HeaderBound), certificate) && r.Header.Get("X-Bindnet-TLS-Version") == "TLSv1.3"
}

func (c *consent) Repass(ctx context.Context, r *http.Request) (pairing.RelayGrant, error) {
	grant := pairing.RelayGrant{Host: r.Header.Get("X-Bindnet-Host")}
	grant.PairingID, grant.Service, grant.OwnerFingerprint = idAB, service, r.Header.Get(pairing.HeaderRelayTo)
	grant.To.PeerFingerprint = fpA
	grant.Owner = c.owner
	if !holds(r, idAB) || r.Header.Get(pairing.HeaderRelayFor) != "" || !slices.Contains([]string{"direct", "gateway"}, r.Header.Get("X-Bindnet-Entrance")) {
		return grant, &pairing.RelayRefusal{Status: http.StatusForbidden, Message: "recusado"}
	}
	return c.RenewRelay(ctx, grant)
}

func (c *consent) RenewRelay(_ context.Context, grant pairing.RelayGrant) (pairing.RelayGrant, error) {
	if c.withdrawn.Load() {
		return grant, &pairing.RelayRefusal{Status: http.StatusForbidden, Message: "retirado"}
	}
	return grant, nil
}

type rig struct {
	consent *consent
	owner   *owner
	relay   *meshrelay.Relay
	client  *http.Client
	roots   *x509.CertPool
	mu      sync.Mutex
	asked   http.Header // o que o nginx de C perguntou
	origin  http.Header // o que chegou ao servico
	path    string
}

func serve(t *testing.T, address string, handler http.Handler) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
}

func start(t *testing.T) *rig {
	dir := root(t)
	mine, withC := asA(t, dir)
	r := &rig{consent: &consent{owner: withC}, roots: x509.NewCertPool()}
	r.roots.AppendCertsFromPEM([]byte(read(t, dir, "ca-a.pem")))
	r.relay = meshrelay.New(r.consent)
	serve(t, ipA+":8090", mine.Wrap(http.NotFoundHandler()))
	serve(t, ipB+":8090", r.relay.Wrap(http.NotFoundHandler()))
	ofC, handler := asC(t, http.HandlerFunc(func(w http.ResponseWriter, ask *http.Request) {
		if ask.Header.Get(pairing.HeaderBound) != "" { // o site do servico pergunta outra vez, ja como local
			r.mu.Lock()
			r.asked = ask.Header.Clone()
			r.mu.Unlock()
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	r.owner = ofC
	serve(t, ipC+":8090", handler)
	serve(t, ipC+":8000", http.HandlerFunc(r.serveOrigin))
	r.client = r.from("")
	t.Cleanup(r.client.CloseIdleConnections)
	for start := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		if response, err := r.client.Get("https://" + service + "/"); err == nil && response.Body.Close() == nil && response.StatusCode == 200 {
			return r
		} else if time.Since(start) > 10*time.Second {
			t.Fatalf("os nginx nao arrancaram: %v %v", response, err)
		}
	}
}

// from e um browser que usa o DNS de A; source escolhe de que IP pede.
func (r *rig) from(source string) *http.Client {
	dialer := &net.Dialer{}
	if source != "" {
		dialer.LocalAddr = &net.TCPAddr{IP: net.ParseIP(source)}
	}
	return &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: r.roots},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, ipA+":443")
		}}}
}

func (r *rig) serveOrigin(w http.ResponseWriter, request *http.Request) {
	r.mu.Lock()
	r.origin, r.path = request.Header.Clone(), request.RequestURI
	r.mu.Unlock()
	switch request.URL.Path {
	case "/ws":
		conn, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		io.Copy(conn, bufio.NewReader(buffer))
	case "/upload":
		size, _ := io.Copy(io.Discard, request.Body)
		w.Header().Set("X-Size", time.Duration(size).String())
	case "/big":
		w.Header().Set("Content-Length", "104857600")
		block := make([]byte, 1<<20)
		for range 100 {
			w.Write(block)
		}
	default:
		io.WriteString(w, "ola")
	}
}
