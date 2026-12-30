package routerconn

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestWithSessionSerializes(t *testing.T) {
	var running int
	var maxRunning int
	var mutex sync.Mutex
	track := func() func() {
		mutex.Lock()
		running++
		if running > maxRunning {
			maxRunning = running
		}
		mutex.Unlock()
		return func() {
			mutex.Lock()
			running--
			mutex.Unlock()
		}
	}

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = WithSession(context.Background(), func(ctx context.Context) error {
				done := track()
				defer done()
				time.Sleep(20 * time.Millisecond)
				return nil
			})
		}()
	}
	wg.Wait()
	if maxRunning != 1 {
		t.Fatalf("mais de uma sessão correu ao mesmo tempo: %d", maxRunning)
	}
}

func TestWithSessionBusy(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	go func() {
		_ = WithSession(context.Background(), func(ctx context.Context) error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := WithSession(ctx, func(ctx context.Context) error { return nil })
	close(release)
	if err != ErrBusy {
		t.Fatalf("esperava ErrBusy, obteve %v", err)
	}
}
