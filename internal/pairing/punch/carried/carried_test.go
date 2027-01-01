package carried_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/punch/carried"
)

// held avisa quando o fluxo se fecha.
type held struct {
	net.Conn
	closed chan struct{}
	once   *sync.Once
}

func (h held) Close() error { h.once.Do(func() { close(h.closed) }); return h.Conn.Close() }

func hold(c net.Conn) held { return held{c, make(chan struct{}), new(sync.Once)} }

type bag struct {
	io.Reader
	closed bool
}

func (*bag) Write(b []byte) (int, error) { return len(b), nil }
func (b *bag) Close() error              { b.closed = true; return nil }

// O que chega partido, vazio ou grande de mais fecha o fluxo sem estourar.
func TestBrokenBytesCloseTheStream(t *testing.T) {
	for name, raw := range map[string][]byte{"nada": nil, "meio": {0}, "vazio": {0, 0, 1}, "grande": {0xff, 0xff, 1, 2}, "cortado": {0, 9, 1, 2}} {
		c := carried.New(&bag{Reader: bytes.NewReader(raw)})
		if n, _, err := c.ReadFrom(make([]byte, 1500)); err == nil || n != 0 {
			t.Error(name, n, err)
		}
	}
	c := carried.New(&bag{Reader: bytes.NewReader([]byte{0, 5, 'a', 'b', 'c', 'd', 'e', 0, 1, 'z'})})
	small := make([]byte, 2)
	if n, _, err := c.ReadFrom(small); err != nil || string(small[:n]) != "ab" {
		t.Fatal(string(small), err)
	}
	if n, _, err := c.ReadFrom(small); err != nil || string(small[:n]) != "z" {
		t.Fatal("o resto de um pacote passou para o seguinte", string(small[:n]), err)
	}
}

func TestTheSameQUICRunsOverAStream(t *testing.T) {
	one, two := net.Pipe()
	near, far := hold(one), hold(two)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got := make(chan *punch.Conn, 1)
	go func() { c, _ := punch.Over(ctx, far, false); got <- c }()
	a, err := punch.Over(ctx, near, true)
	b := <-got
	if err != nil || b == nil || !a.Relayed() || a.Remote().IsValid() {
		t.Fatal(a, b, err)
	}
	sent := bytes.Repeat([]byte("bindnet"), 100_000)
	go func() {
		if out, err := a.Open(ctx); err == nil {
			_, _ = out.Write(sent)
			out.Close()
		}
	}()
	in, err := b.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if read, err := io.ReadAll(in); err != nil || !bytes.Equal(read, sent) {
		t.Fatal(len(read), err)
	}
	a.Close()
	for name, done := range map[string]<-chan struct{}{"o outro lado não soube do fim": b.Done(), "um fio ficou aberto": near.closed, "o outro fio ficou aberto": far.closed} {
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal(name)
		}
	}
}
