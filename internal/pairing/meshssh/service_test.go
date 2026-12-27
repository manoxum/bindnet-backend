package meshssh

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestDecideSSHWithoutWaiter(t *testing.T) {
	s := &SSH{}
	if err := s.DecideSSH(1, true); err == nil {
		t.Error("decidir um pedido inexistente devia falhar")
	}
	ch := s.sshWaiter(7)
	if err := s.DecideSSH(7, false); err != nil {
		t.Fatal(err)
	}
	if <-ch {
		t.Error("a decisao devia ser negar")
	}
	if err := s.DecideSSH(7, true); err == nil {
		t.Error("segunda decisao devia falhar")
	}
}

// Revogado o acesso, uma sessao ja aberta cai em menos de 2 s, dos dois lados.
func TestARevokedSessionFalls(t *testing.T) {
	here, there := net.Pipe()
	defer there.Close()
	var allowed atomic.Bool
	allowed.Store(true)
	stop := cutWhenRefused(here, func(context.Context) bool { return allowed.Load() })
	defer stop()
	_ = there.SetReadDeadline(time.Now().Add(recheck + recheck/2))
	if _, err := there.Read(make([]byte, 1)); err == nil || !err.(net.Error).Timeout() {
		t.Fatalf("a sessao caiu com o acesso a valer: %v", err)
	}
	allowed.Store(false)
	revoked := time.Now()
	_ = there.SetReadDeadline(revoked.Add(5 * time.Second))
	if _, err := there.Read(make([]byte, 1)); err == nil || time.Since(revoked) > 2*time.Second {
		t.Fatalf("a sessao ficou aberta %s: %v", time.Since(revoked), err)
	}
}
