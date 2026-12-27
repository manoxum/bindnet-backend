// Package agenttest faz de agente nos testes: atende a entrada dos servicos como
// o programa verdadeiro (services/bindnet-remote, src/tunnel/entrance).
package agenttest

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"io"
	"net"
	"sync/atomic"
	"testing"
)

// Agent leva cada ligacao aceite a To.
type Agent struct {
	Address string
	Key     []byte
	// To abre o lado de la; nil recusa, como sem canal com o outro no.
	To func() (net.Conn, error)
	// Serving e a resposta a pergunta pelo uso do outro no.
	Serving atomic.Bool
	// Media e a resposta a pergunta pelos meios; negativo faz de agente antigo.
	Media  atomic.Int32
	Opened atomic.Int32
}

// Start poe o agente a escuta.
func Start(t testing.TB, key []byte, to func() (net.Conn, error)) *Agent {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	agent := &Agent{Address: listener.Addr().String(), Key: key, To: to}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go agent.attend(conn)
		}
	}()
	return agent
}

func (a *Agent) attend(conn net.Conn) {
	defer conn.Close()
	head, mine, proof := make([]byte, 5+16+32), bytes.Repeat([]byte{7}, 32), make([]byte, 32)
	if _, err := io.ReadFull(conn, head); err != nil {
		return
	}
	_, _ = conn.Write(mine)
	sign := func(side string, extra ...byte) []byte {
		h := hmac.New(sha256.New, a.Key)
		for _, part := range [][]byte{[]byte("bindnet-entrance-v1:" + side), head[4:], mine, extra} {
			h.Write(part)
		}
		return h.Sum(nil)
	}
	if _, err := io.ReadFull(conn, proof); err != nil || !hmac.Equal(proof, sign("painel")) {
		return
	}
	if head[4] == 4 && a.Media.Load() < 0 {
		return
	}
	answer := func(yes byte) { _, _ = conn.Write(append([]byte{yes}, sign("agente", yes)...)) }
	if head[4] == 4 {
		answer(byte(a.Media.Load()))
		return
	}
	if head[4] == 3 {
		if a.Serving.Load() {
			answer(1)
		} else {
			answer(0)
		}
		return
	}
	far, err := net.Conn(nil), io.ErrClosedPipe
	if a.To != nil {
		far, err = a.To()
	}
	if err != nil {
		answer(0)
		return
	}
	defer far.Close()
	a.Opened.Add(1)
	answer(1)
	go func() { _, _ = io.Copy(far, conn); far.Close() }()
	_, _ = io.Copy(conn, far)
}
