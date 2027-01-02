package remotecontrol

import (
	"context"
	"testing"
	"time"

	"bindnet/backend/internal/permissions"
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

// O dono fecha os pedidos de um no; o que ja estava acordado continua.
func TestRequestsFollowThePermissions(t *testing.T) {
	ctx := context.Background()
	a, b, _, pb := pair(t)
	allow := func(key, value string) {
		if err := permissions.Save(ctx, pb.db, pairID, false, permissions.Choices{key: value}); err != nil {
			t.Fatal(err)
		}
	}
	allow("control", permissions.Off)
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend}, ""); err == nil || node(t, b).State == StatePendingIn {
		t.Fatal("pediu controle com os pedidos fechados", err)
	}
	allow("control", permissions.On)
	allow(permissions.DisplayRequest, permissions.Off)
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend}, ""); err != nil || node(t, b).State != StatePendingIn {
		t.Fatal(err)
	}
	if _, err := b.Accept(ctx, pairID, Terms{Mode: ModeReceive}); err != nil {
		t.Fatal(err)
	}
	allow(permissions.ControlRequest, permissions.Off)
	if node(t, b).State != StateActive || node(t, a).State != StateActive {
		t.Fatal("fechar os pedidos acabou com o acordo")
	}
	if _, err := a.End(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // o aviso segue à parte
	if got := node(t, b).State; got != StateEnded {
		t.Fatal("encerrar tem de passar sempre", got)
	}
}

// Um no alterado que repita, sem senha, o identificador de um acordo acabado nao o faz voltar.
func TestAnEndedAgreementIsNotAskedAgain(t *testing.T) {
	ctx := context.Background()
	a, b, _, pb := pair(t)
	terms := Terms{Mode: ModeSend, Minutes: 60, Screen: true}
	if _, err := a.Request(ctx, pairID, terms); err != nil {
		t.Fatal(err)
	}
	again := message{Action: "request", GrantID: node(t, b).Grant.ID, Terms: terms}
	// Ainda por responder: reenviar o mesmo pedido continua a valer.
	if _, err := b.receive(ctx, pb.pairing(), again); err != nil || node(t, b).State != StatePendingIn {
		t.Fatalf("reenvio: %v %s", err, node(t, b).State)
	}
	if _, err := b.Accept(ctx, pairID, terms.reversed()); err != nil {
		t.Fatal(err)
	}
	if _, err := b.End(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.receive(ctx, pb.pairing(), again); err == nil || node(t, b).State != StateEnded {
		t.Fatalf("o acordo encerrado voltou: %v %s", err, node(t, b).State)
	}
	if _, err := a.Request(ctx, pairID, terms); err != nil || node(t, b).State != StatePendingIn {
		t.Fatalf("um pedido novo devia chegar: %v %s", err, node(t, b).State)
	}
}
