package remotecontrol

import (
	"context"
	"testing"
	"time"
)

// Enquanto a alteracao espera, o acordo em vigor continua dos dois lados; recusar ou
// cancelar apaga so a proposta, aceitar substitui o acordo.
func TestAChangeWaitsBesideTheAgreementInForce(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	little, more := Terms{Mode: ModeSend, Minutes: 15}, Terms{Mode: ModeSend, Minutes: 60, Screen: true}
	agreed(t, a, b, little)
	key := node(t, a).Grant.ID
	propose := func() {
		t.Helper()
		got, err := a.Adjust(ctx, pairID, more)
		if err != nil || got.State != StateActive || got.Sent == nil {
			t.Fatalf("%+v %v", got, err)
		}
		mine, theirs := node(t, a), node(t, b)
		if mine.Grant.ID != key || theirs.Grant.ID != key || mine.Screen || theirs.Received == nil || !theirs.Received.Screen {
			t.Fatalf("%+v %+v", mine, theirs)
		}
	}
	gone := func() {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); node(t, a).Sent != nil || node(t, b).Received != nil; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("a proposta ficou")
			}
		}
		if node(t, a).Grant.ID != key || node(t, b).Grant.ID != key || node(t, a).State != StateActive {
			t.Fatal("o acordo em vigor mudou")
		}
	}
	propose()
	if _, err := b.Withdraw(ctx, pairID, false); err != nil {
		t.Fatal(err)
	}
	gone()
	propose()
	if _, err := a.Withdraw(ctx, pairID, true); err != nil {
		t.Fatal(err)
	}
	gone()
	propose()
	if _, err := b.Accept(ctx, pairID, more.reversed()); err != nil {
		t.Fatal(err)
	}
	mine, theirs := node(t, a), node(t, b)
	if mine.Grant.ID == key || mine.Grant.ID != theirs.Grant.ID || !mine.Screen || mine.Sent != nil || theirs.Received != nil {
		t.Fatalf("%+v %+v", mine, theirs)
	}
	// Encerrar leva as propostas consigo.
	agreedMore := Terms{Mode: ModeBoth, Minutes: 60, Screen: true}
	if _, err := a.Adjust(ctx, pairID, agreedMore); err != nil {
		t.Fatal(err)
	}
	if _, err := a.End(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	if found, err := a.proposals(ctx, pairID); err != nil || found.Sent != nil {
		t.Fatalf("%+v %v", found, err)
	}
}
