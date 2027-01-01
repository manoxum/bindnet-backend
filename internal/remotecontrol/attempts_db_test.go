package remotecontrol

import (
	"context"
	"errors"
	"testing"

	"bindnet/backend/internal/remotecontrol/users"
)

func TestTheOwnerResetsTheAttemptsOfABlockedNode(t *testing.T) {
	a, b, _, _ := pair(t)
	ctx := context.Background()
	terms := Terms{Mode: ModeSend, Minutes: 60}
	if _, err := b.SetPassword(ctx, pairID, "senha-certa-1", false); err != nil {
		t.Fatal(err)
	}
	for range users.MaxFailures {
		_, _ = a.Request(ctx, pairID, terms, "senha-errada")
		_, _ = a.End(ctx, pairID)
	}
	blocked := func() bool {
		nodes, err := b.Nodes(ctx)
		if err != nil || len(nodes) != 1 {
			t.Fatal(nodes, err)
		}
		return nodes[0].LockedUntil != nil
	}
	if _, err := a.Request(ctx, pairID, terms, "senha-certa-1"); err == nil || !blocked() {
		t.Fatal("devia estar bloqueado", err)
	}
	_, _ = a.End(ctx, pairID)
	if _, err := b.ResetAttempts(ctx, pairID); err != nil || blocked() {
		t.Fatal("continua bloqueado", err)
	}
	if _, err := a.Request(ctx, pairID, terms, "senha-certa-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ResetAttempts(ctx, pairID); !errors.Is(err, errStillHere) {
		t.Fatal("quem esta a controlar nao repoe", err)
	}
}

func TestAPINFromFarIsNotCounted(t *testing.T) {
	a, b, _, _ := pair(t)
	ctx := context.Background()
	if _, err := b.SetPassword(ctx, pairID, "senha-certa-1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := b.db.ExecContext(ctx, `UPDATE mesh_remote_user_node SET pin_key = 'ab' WHERE pairing_id = $1::uuid`, pairID); err != nil {
		t.Fatal(err)
	}
	for range users.MaxFailures + 1 {
		if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: 60}, "482913"); err == nil {
			t.Fatal("o PIN abriu de longe")
		}
		_, _ = a.End(ctx, pairID)
	}
	nodes, err := b.Nodes(ctx)
	if err != nil || nodes[0].LockedUntil != nil {
		t.Fatal("um PIN nao verificado contou", nodes, err)
	}
}
