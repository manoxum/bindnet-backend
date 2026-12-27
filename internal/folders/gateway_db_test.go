package folders

import (
	"context"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/media"
)

// O gateway so serve uma pasta se o dono o ligar, e fechar corta quem passa por ele.
func TestGatewayOnlyWhenTheOwnerAllows(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b := active(t)
	a.medium = media.Gateway
	go a.program(ctx)
	time.Sleep(100 * time.Millisecond)
	if _, err := b.Connect(ctx, shareID); StatusOf(err) != http.StatusForbidden {
		t.Fatalf("passou pelo gateway sem o dono o ligar: %v", err)
	}
	if _, err := b.SetGateway(ctx, shareID, true); err == nil {
		t.Fatal("quem recebe escolheu por onde passa")
	}
	if _, err := a.SetGateway(ctx, shareID, true); err != nil || !a.state(t).Gateway || !b.state(t).Gateway {
		t.Fatal(err, a.state(t).Gateway, b.state(t).Gateway)
	}
	conn, _ := open(t, b)
	a.offline = true // fechar vale mesmo sem o outro responder
	if _, err := a.SetGateway(ctx, shareID, false); err != nil || a.state(t).Gateway {
		t.Fatal(err)
	}
	closes(t, conn)
	if _, err := b.Connect(ctx, shareID); StatusOf(err) != http.StatusForbidden {
		t.Fatalf("continuou a passar: %v", err)
	}
}
