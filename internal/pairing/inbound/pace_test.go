package inbound

import (
	"fmt"
	"testing"
	"time"
)

func TestPairingRequestsFromOneSourceAreLimited(t *testing.T) {
	pace, now := &requestPace{}, time.Now()
	for i := 0; i < requestsPerSource; i++ {
		if !pace.allow("192.168.1.9", now) {
			t.Fatalf("recusou o pedido %d", i+1)
		}
	}
	if pace.allow("192.168.1.9", now) || !pace.allow("192.168.1.10", now) {
		t.Fatal("só a origem que pediu vezes demais fica à espera")
	}
	if !pace.allow("192.168.1.9", now.Add(requestWindow)) {
		t.Fatal("passado o prazo volta a poder pedir")
	}
}

func TestChangingAddressDoesNotFillTheList(t *testing.T) {
	pace, now := &requestPace{}, time.Now()
	allowed := 0
	for i := 0; i < 100; i++ {
		if pace.allow(fmt.Sprint("10.0.0.", i), now) {
			allowed++
		}
	}
	if allowed != requestsOverall || allowed >= maxPendingIn {
		t.Fatalf("passaram %d pedidos: têm de ficar abaixo dos %d que enchem a lista", allowed, maxPendingIn)
	}
	if len(pace.bySource) != requestsOverall {
		t.Fatalf("origens recusadas não ficam na memória: %d", len(pace.bySource))
	}
}
