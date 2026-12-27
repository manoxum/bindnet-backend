package channel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/reach"
)

// flaky e o outro no com dois enderecos na rede local; handle ve cada tentativa.
func flaky(t *testing.T, handle func(attempt int32, w http.ResponseWriter, r *http.Request)) (*node, *atomic.Int32) {
	n, attempts := newNode(t, pairing.DirectDomain), &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handle(attempts.Add(1), w, r) }))
	t.Cleanup(server.Close)
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	HTTPClient, reach.Dial = &http.Client{Transport: &http.Transport{DialContext: dial}}, dial
	n.pairing.PeerCA = "" // em claro: conta-se quantas vezes chegou, nao como
	n.pairing.Channels = []string{"192.0.2.1:8531", "192.0.2.2:8531"}
	return n, attempts
}

func hangUp(w http.ResponseWriter) {
	if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
		conn.Close()
	}
}

// O ficheiro chegou inteiro e a resposta perdeu-se: repetir por outro caminho
// punha-o la duas vezes.
func TestALostAnswerDoesNotDeliverTwice(t *testing.T) {
	var kept atomic.Int32
	n, attempts := flaky(t, func(_ int32, w http.ResponseWriter, r *http.Request) {
		if size, _ := io.Copy(io.Discard, r.Body); size == r.ContentLength {
			kept.Add(1)
		}
		hangUp(w)
	})
	err := n.put(n.pairing, 64<<10)
	if !errors.Is(err, pairing.ErrMaybeDone) || kept.Load() != 1 || attempts.Load() != 1 {
		t.Fatalf("%v; guardado %d vezes em %d tentativas", err, kept.Load(), attempts.Load())
	}
}

// Um envio cortado a meio nunca conta do outro lado: segue pelo caminho seguinte.
func TestAnUnfinishedUploadGoesOnByTheNextPath(t *testing.T) {
	var kept atomic.Int32
	n, attempts := flaky(t, func(attempt int32, w http.ResponseWriter, r *http.Request) {
		if attempt == 1 {
			_, _ = io.CopyN(io.Discard, r.Body, 1<<20)
			hangUp(w)
			return
		}
		if size, _ := io.Copy(io.Discard, r.Body); size == r.ContentLength {
			kept.Add(1)
		}
	})
	// Maior do que o que cabe nos buffers do sistema: o corte apanha-o por ler.
	if err := n.put(n.pairing, 64<<20); err != nil || kept.Load() != 1 || attempts.Load() != 2 {
		t.Fatalf("%v; guardado %d vezes em %d tentativas", err, kept.Load(), attempts.Load())
	}
}

// Ler nao muda nada do outro lado: repete-se sempre.
func TestReadsAreRepeated(t *testing.T) {
	n, attempts := flaky(t, func(attempt int32, w http.ResponseWriter, _ *http.Request) {
		if attempt == 1 {
			hangUp(w)
			return
		}
		_, _ = io.WriteString(w, "ok")
	})
	resp, err := n.channel.PeerRequest(context.Background(), n.pairing, http.MethodGet, "/"+n.pairing.ID+"/files/shared", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if text, _ := io.ReadAll(resp.Body); strings.TrimSpace(string(text)) != "ok" || attempts.Load() != 2 {
		t.Fatal(string(text), attempts.Load())
	}
}
