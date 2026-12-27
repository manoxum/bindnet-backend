package channel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// flaky e o outro no com dois enderecos na rede local; handle ve cada tentativa.
func flaky(t *testing.T, handle func(attempt int32, w http.ResponseWriter, r *http.Request)) (*node, *atomic.Int32) {
	attempts := &atomic.Int32{}
	n := newNode(t, pairing.DirectDomain, func(w http.ResponseWriter, r *http.Request) { handle(attempts.Add(1), w, r) })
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

// Um erro do servidor num envio que saiu inteiro nao se repete agora, mas o
// caminho fica para o fim: o envio seguinte ja nao cai nele.
func TestAServerErrorRestsThePath(t *testing.T) {
	n, attempts := flaky(t, func(_ int32, w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusBadGateway)
	})
	n.pairing.Channels = []string{"192.0.2.1:8531"}
	first := func() string {
		for path := range n.channel.Pairing.PeerPaths(context.Background(), n.pairing) {
			return path.Medium
		}
		return ""
	}
	if got := first(); got != media.Network {
		t.Fatal(got)
	}
	if err := n.put(n.pairing, 1024); err != nil || attempts.Load() != 1 {
		t.Fatal(err, attempts.Load()) // a resposta 502 e de quem pediu
	}
	if got := first(); got != media.P2P {
		t.Fatal("o endereco avariado continuava em primeiro:", got)
	}
}
