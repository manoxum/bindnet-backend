package limits

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBackoffDoublesUpToAnHour(t *testing.T) {
	limiter, now := &Backoff{}, time.Now()
	for i := 1; i <= free; i++ {
		if wait, closed := limiter.Reserve(now); wait != 0 || closed != (i == free) {
			t.Fatalf("tentativa %d: espera=%v fechou=%v", i, wait, closed)
		}
	}
	for _, want := range []time.Duration{1, 2, 4, 8, 16, 32, 60, 60} {
		wait, _ := limiter.Reserve(now)
		if wait != want*time.Minute {
			t.Fatalf("espera %v, devia ser %v min", wait, int(want))
		}
		now = now.Add(wait)
		if wait, closed := limiter.Reserve(now); wait != 0 || closed {
			t.Fatal("ao fim da espera ha direito a uma tentativa")
		}
	}
	limiter.Reset()
	if wait, _ := limiter.Reserve(now); wait != 0 {
		t.Fatal("uma tentativa certa devia limpar a contagem")
	}
}

func TestSimultaneousGuessesDoNotPassTheLimit(t *testing.T) {
	var limiter Backoff
	var passed atomic.Int32
	var group sync.WaitGroup
	for range 200 {
		group.Go(func() {
			if wait, _ := limiter.Reserve(time.Now()); wait == 0 {
				passed.Add(1)
			}
		})
	}
	group.Wait()
	if passed.Load() != free {
		t.Fatalf("passaram %d", passed.Load())
	}
}
