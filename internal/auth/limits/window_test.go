package limits

import (
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	limiter, now := &Window{}, time.Now()
	for i := 0; i < WindowAttempts; i++ {
		if _, ok := limiter.Reserve(now); !ok {
			t.Fatalf("tentativa %d deveria passar", i+1)
		}
	}
	if wait, ok := limiter.Reserve(now.Add(time.Second)); ok || wait != windowLength-time.Second {
		t.Fatalf("deveria recusar ate ao fim da janela: ok=%v espera=%v", ok, wait)
	}
	if _, ok := limiter.Reserve(now.Add(windowLength)); !ok {
		t.Fatal("a janela seguinte deveria aceitar de novo")
	}
}
