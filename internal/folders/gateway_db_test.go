package folders

import (
	"context"
	"net/http"
	"strings"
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
	if _, err := b.Connect(ctx, shareID); StatusOf(err) != http.StatusMisdirectedRequest {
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
	if _, err := b.Connect(ctx, shareID); StatusOf(err) != http.StatusMisdirectedRequest {
		t.Fatalf("continuou a passar: %v", err)
	}
}

// Com um celular nada se envia: ele le o que lhe oferecem, aceita e encerra por pedidos dele.
func TestPhoneReadsTheOfferAndAnswers(t *testing.T) {
	ctx := context.Background()
	a, _ := nodes(t)
	a.mobile, a.offline = true, true // chamar o outro falharia
	phone := a.pairing()
	if _, err := a.Offer(ctx, Folder{ID: shareID, PairingID: pairID, Name: "Fotos"}); err != nil {
		t.Fatal(err)
	}
	offered := func(state string) {
		t.Helper()
		list, err := a.ForPhone(ctx, phone)
		if err != nil || state == "" && len(list) != 0 || state != "" && (len(list) != 1 || list[0].State != state) {
			t.Fatal(state, list, err)
		}
	}
	offered("pending")
	if err := a.Receive(ctx, phone, Message{Action: "offer", ShareID: strings.Repeat("b", 32), Name: "do celular"}); StatusOf(err) != http.StatusForbidden {
		t.Fatalf("o celular ofereceu uma pasta: %v", err)
	}
	if err := a.Receive(ctx, phone, Message{Action: "accept", ShareID: shareID}); err != nil {
		t.Fatal(err)
	}
	offered("active")
	if _, err := a.SetGateway(ctx, shareID, true); err != nil || !a.state(t).Gateway {
		t.Fatal(err)
	}
	if err := a.Receive(ctx, phone, Message{Action: "end", ShareID: shareID}); err != nil || a.state(t).State != StateEnded {
		t.Fatal(err, a.state(t).State)
	}
	offered("")
}
