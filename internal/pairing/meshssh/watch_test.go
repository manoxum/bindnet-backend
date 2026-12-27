package meshssh

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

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
