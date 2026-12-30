package routerconn

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestSessionReadUntilSkipsIAC(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer listener.Close()

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// Negoceia uma opção (o cliente deve recusar) e só depois manda o prompt.
		_, _ = conn.Write([]byte{telnetIAC, telnetWILL, 1})
		_, _ = conn.Write([]byte("Username:"))
	}()

	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port := mustAtoi(t, portText)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	session, err := Dial(ctx, host, port)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer session.Close()

	text, err := session.ReadUntil(ctx, "Username:")
	if err != nil {
		t.Fatalf("ReadUntil: %v", err)
	}
	if text != "Username:" {
		t.Fatalf("got %q", text)
	}
}

func TestSessionReadUntilTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer listener.Close()

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		time.Sleep(time.Second)
	}()

	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port := mustAtoi(t, portText)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	session, err := Dial(ctx, host, port)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer session.Close()

	if _, err := session.ReadUntil(ctx, "nunca aparece"); err != ErrTimeout {
		t.Fatalf("esperava ErrTimeout, obteve %v", err)
	}
}

func mustAtoi(t *testing.T, text string) int {
	t.Helper()
	value := 0
	for _, c := range text {
		if c < '0' || c > '9' {
			t.Fatalf("porta inválida: %q", text)
		}
		value = value*10 + int(c-'0')
	}
	return value
}
