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

// Com o gateway ligado, se o dono cair (desligado, a reiniciar) nenhum caminho responde: o
// erro passa a dizer isso mesmo, em vez do erro cru da ligacao.
func TestGatewayPeerDownIsClear(t *testing.T) {
	ctx := context.Background()
	a, b := active(t)
	a.medium = media.Gateway
	if _, err := a.SetGateway(ctx, shareID, true); err != nil {
		t.Fatal(err)
	}
	a.web.Close() // o dono desapareceu de vez: nenhum caminho (nem o gateway) responde
	_, err := b.Connect(ctx, shareID)
	if StatusOf(err) != http.StatusServiceUnavailable || err == nil || err.Error() != errPeerDown.reason {
		t.Fatalf("esperava o aviso de computador inalcancavel: %v", err)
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
		list, _, err := a.ForPhone(ctx, phone)
		if err != nil || state == "" && len(list) != 0 || state != "" && (len(list) != 1 || list[0].State != state) {
			t.Fatal(state, list, err)
		}
	}
	offered("pending")
	// O celular tambem oferece: aceite aqui, ele le que ja a pode servir.
	own := strings.Repeat("b", 32)
	if err := a.Receive(ctx, phone, Message{Action: "offer", ShareID: own, Name: "do celular"}); err != nil {
		t.Fatal(err)
	}
	if _, mine, _ := a.ForPhone(ctx, phone); len(mine) != 1 || mine[0].ID != own || mine[0].State != "pending" {
		t.Fatalf("oferta do celular: %+v", mine)
	}
	if f, err := a.Accept(ctx, own, true); err != nil || f.State != StateActive || !f.Linked {
		t.Fatalf("%+v %v", f, err)
	}
	if _, mine, _ := a.ForPhone(ctx, phone); len(mine) != 1 || mine[0].State != "active" {
		t.Fatalf("aceite: %+v", mine)
	}
	if err := a.Receive(ctx, phone, Message{Action: "end", ShareID: own}); err != nil {
		t.Fatal(err)
	}
	if _, mine, _ := a.ForPhone(ctx, phone); len(mine) != 0 {
		t.Fatalf("encerrada: %+v", mine)
	}
	if err := remove(ctx, a.db, own); err != nil {
		t.Fatal(err)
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
