package reach

import (
	"context"
	"net"
	"slices"
	"testing"
	"time"
)

// answering faz de rede: so os enderecos dados aceitam, os outros calam-se.
func answering(t *testing.T, alive ...string) {
	before := Dial
	Dial = func(ctx context.Context, _, address string) (net.Conn, error) {
		if slices.Contains(alive, address) {
			near, far := net.Pipe()
			far.Close()
			return near, nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	t.Cleanup(func() { Dial = before })
}

func base(channel string) string { return "http://" + channel + "/x" }

func TestDeadAddressesCostOneWaitAndAreRemembered(t *testing.T) {
	answering(t)
	var memory Memory
	dead := []string{"192.0.2.1:80", "192.0.2.2:80", "192.0.2.3:80", "192.0.2.4:80"}
	started := time.Now()
	for channel := range memory.Open(context.Background(), dead, base) {
		t.Fatal("respondeu", channel)
	}
	if took := time.Since(started); took > Wait+500*time.Millisecond {
		t.Fatalf("quatro enderecos mortos custaram %v", took)
	}
	fresh, resting := memory.Split(append(dead, "192.0.2.9:80"))
	if !slices.Equal(fresh, []string{"192.0.2.9:80"}) || !slices.Equal(resting, dead) {
		t.Fatal(fresh, resting)
	}
}

func TestTheOneThatAnswersDoesNotWaitForTheOthers(t *testing.T) {
	answering(t, "192.0.2.2:80")
	var memory Memory
	started := time.Now()
	for channel := range memory.Open(context.Background(), []string{"192.0.2.1:80", "192.0.2.2:80"}, base) {
		if channel != "192.0.2.2:80" || time.Since(started) > Wait/2 {
			t.Fatal(channel, time.Since(started))
		}
		break
	}
	// O que ficou por responder nao conta como falhado.
	if _, resting := memory.Split([]string{"192.0.2.1:80"}); len(resting) != 0 {
		t.Fatal("lembrou-se de um canal que nao chegou a responder")
	}
}

func TestGivingUpTeachesNothing(t *testing.T) {
	answering(t)
	var memory Memory
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range memory.Open(ctx, []string{"192.0.2.1:80"}, base) {
		t.Fatal("respondeu")
	}
	if _, resting := memory.Split([]string{"192.0.2.1:80"}); len(resting) != 0 {
		t.Fatal("quem desistiu marcou o canal")
	}
}
