package agentlink

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"time"
)

// A entrada do agente (src/tunnel/entrance): cada ligacao prova que vem do
// backend, com um numero ao acaso de cada lado, e a resposta vem assinada.
const (
	entranceOpen = "BNGW\x02"
	entranceAsk  = "BNGW\x03"
	// entranceWait: tudo se passa dentro deste computador.
	entranceWait = 2 * time.Second
)

var (
	// ErrClosed: o agente esta aberto, mas agora nao tem canal com esse no.
	ErrClosed = errors.New("sem internet direta com esse Bindnet agora")
	errFake   = errors.New("a resposta não é do agente deste computador")
)

// turns limita os pedidos ao mesmo tempo: o agente poe cada origem numa fila
// curta, e o backend e uma so origem.
var turns = make(chan struct{}, 4)

// Open abre uma ligacao aos servicos do outro no pela internet direta.
func Open(ctx context.Context, keys Keys) (net.Conn, error) {
	return talk(ctx, entranceOpen, keys)
}

// Serving diz se o outro no tem agora ligacoes abertas aos servicos deste
// computador pela internet direta. So o agente o sabe.
func Serving(ctx context.Context, keys Keys) bool {
	conn, err := talk(ctx, entranceAsk, keys)
	if err == nil {
		conn.Close()
	}
	return err == nil
}

func talk(ctx context.Context, kind string, keys Keys) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, entranceWait)
	defer cancel()
	select {
	case turns <- struct{}{}:
		defer func() { <-turns }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	mine := make([]byte, 32)
	if _, err := rand.Read(mine); err != nil {
		return nil, err
	}
	conn, err := Dial(ctx, kind+string(keys.ID[:])+string(mine))
	if err != nil {
		return nil, err
	}
	// Quem pediu pode desistir a meio.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	err = prove(conn, kind[len(kind)-1:], keys, mine)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func prove(conn net.Conn, kind string, keys Keys, mine []byte) error {
	theirs := make([]byte, 32)
	if _, err := io.ReadFull(conn, theirs); err != nil {
		return err
	}
	sign := func(side string, extra ...byte) []byte {
		h := hmac.New(sha256.New, keys.Entrance)
		for _, part := range [][]byte{[]byte("bindnet-entrance-v1:" + side + kind), keys.ID[:], mine, theirs, extra} {
			h.Write(part)
		}
		return h.Sum(nil)
	}
	if _, err := conn.Write(sign("painel")); err != nil {
		return err
	}
	answer := make([]byte, 1+sha256.Size)
	if _, err := io.ReadFull(conn, answer); err != nil {
		return err
	}
	if !hmac.Equal(answer[1:], sign("agente", answer[0])) {
		return errFake
	}
	if answer[0] != 1 {
		return ErrClosed
	}
	return nil
}
