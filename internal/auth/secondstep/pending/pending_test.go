package pending

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestEachValueServesItsOwnerOnce(t *testing.T) {
	var box Box[int]
	now := time.Now()
	id, err := box.Put("a", 7, now)
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := box.Peek("a", id, now); !ok || value != 7 {
		t.Fatal("quem pediu tem de o ver")
	}
	var taken atomic.Int32
	var group sync.WaitGroup
	for range 50 {
		group.Go(func() {
			if _, ok := box.Take("a", id, now); ok {
				taken.Add(1)
			}
		})
	}
	group.Wait()
	if taken.Load() != 1 {
		t.Fatalf("serviu %d vezes", taken.Load())
	}

	other, _ := box.Put("a", 8, now)
	if _, ok := box.Take("b", other, now); ok {
		t.Fatal("outra sessao usou o valor")
	}
	late, _ := box.Put("a", 9, now)
	if _, ok := box.Take("a", late, now.Add(lifetime)); ok {
		t.Fatal("serviu fora de prazo")
	}
}

func TestMemoryIsLimited(t *testing.T) {
	var box Box[int]
	now := time.Now()
	for i := range limit * 3 {
		if _, err := box.Put("a", i, now.Add(time.Duration(i)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	if len(box.items) != limit {
		t.Fatalf("guardou %d", len(box.items))
	}
}
