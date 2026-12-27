//go:build linux

package reach

import (
	"context"
	"io"
	"net"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func linked(t *testing.T) (near, far net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	near, err = Dial(context.Background(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if far, err = listener.Accept(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { near.Close(); far.Close() })
	return near, far
}

func timeoutOf(t *testing.T, conn net.Conn) time.Duration {
	t.Helper()
	value := -1
	raw, err := conn.(syscall.Conn).SyscallConn()
	if err == nil {
		_ = raw.Control(func(fd uintptr) { value, _ = unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT) })
	}
	return time.Duration(value) * time.Millisecond
}

// Um outro lado que morreu nota-se em poucos segundos, e nao nos minutos do sistema.
func TestALinkGivesUpInSeconds(t *testing.T) {
	near, _ := linked(t)
	if got := timeoutOf(t, near); got < 3*time.Second || got > 5*time.Second {
		t.Fatal(got)
	}
}

// Quem recebe um envio grande e para de ler (um disco lento) continua vivo: o envio
// espera por ele, e a seguir a ligacao volta ao limite curto.
func TestASlowReceiverIsNotDead(t *testing.T) {
	near, far := linked(t)
	const size = 32 << 20
	sent := make(chan error, 1)
	go func() {
		_, err := near.Write(make([]byte, size))
		sent <- err
	}()
	time.Sleep(calm + 3*time.Second)
	if n, err := io.CopyN(io.Discard, far, size); err != nil {
		t.Fatal("o envio perdeu-se a meio", n, err)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); timeoutOf(t, near) != calm; time.Sleep(100 * time.Millisecond) {
		if time.Since(start) > 3*time.Second {
			t.Fatal("ficou no limite largo", timeoutOf(t, near))
		}
	}
}
