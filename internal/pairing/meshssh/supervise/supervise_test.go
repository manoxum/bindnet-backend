package supervise

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestUntil(t *testing.T) {
	calls := 0
	reason := until(context.Background(), time.Millisecond, func(context.Context) (string, error) {
		if calls++; calls < 3 {
			return "", nil
		}
		return "revogado", nil
	})
	if reason != "revogado" || calls != 3 {
		t.Error(reason, calls)
	}
	// Falhas soltas nao fecham; seguidas fecham.
	calls = 0
	reason = until(context.Background(), time.Millisecond, func(context.Context) (string, error) {
		if calls++; calls == maxFailures {
			return "", nil
		}
		return "", errors.New("base em baixo")
	})
	if reason != Unconfirmed || calls != 2*maxFailures {
		t.Error(reason, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if reason := until(ctx, time.Millisecond, func(context.Context) (string, error) { return "tarde", nil }); reason != "" {
		t.Error("depois do fim nao ha motivo:", reason)
	}
}
