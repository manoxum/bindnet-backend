package agentlink

import (
	"context"
	"crypto/hmac"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"testing"

	"bindnet/backend/internal/agentlink/agenttest"
)

const shared = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// O identificador e a chave dos canais sao iguais no agente e no app Android.
func TestKeysVector(t *testing.T) {
	keys := KeysOf(shared)
	if id, key := hex.EncodeToString(keys.ID[:]), hex.EncodeToString(keys.Key); id != "f8a1a2c2c364f4292d4440c760e1c619" || key != "c412a4c3a0c976342b74f7abb93398ce0a0b9560daffe1d01bd01b8072a35538" {
		t.Fatal(id, key)
	}
	if hmac.Equal(keys.Key, keys.Entrance) {
		t.Fatal("a entrada tem de ter chave própria")
	}
}

// echo devolve o que recebe.
func echo() (net.Conn, error) {
	near, far := net.Pipe()
	go func() { _, _ = io.Copy(far, far) }()
	return near, nil
}

func use(t *testing.T, agent *agenttest.Agent) *agenttest.Agent {
	before := Address
	Address = agent.Address
	t.Cleanup(func() { Address = before })
	return agent
}

func TestTheEntranceProvesBothSides(t *testing.T) {
	ctx, keys := context.Background(), KeysOf(shared)
	use(t, agenttest.Start(t, keys.Entrance, echo)).Serving.Store(true)
	conn, err := Open(ctx, keys)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	got := make([]byte, 3)
	if _, _ = conn.Write([]byte("ola")); !Serving(ctx, keys) {
		t.Fatal("o agente disse que sim")
	}
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ola" {
		t.Fatal(string(got), err)
	}
	// Outra chave: o agente larga a ligacao.
	if _, err := Open(ctx, KeysOf("bb")); err == nil {
		t.Fatal("abriu com a chave de outro emparelhamento")
	}
}

func TestARefusalAndAFakeAgent(t *testing.T) {
	ctx, keys := context.Background(), KeysOf(shared)
	use(t, agenttest.Start(t, keys.Entrance, nil))
	if _, err := Open(ctx, keys); !errors.Is(err, ErrClosed) || Serving(ctx, keys) {
		t.Fatal(err)
	}
	// Outro programa a escuta na porta do agente diz que sim sem ter a chave.
	use(t, agenttest.Start(t, []byte("outra"), echo)).Serving.Store(true)
	if _, err := Open(ctx, keys); err == nil || Serving(ctx, keys) {
		t.Fatal("aceitou a palavra de outro programa")
	}
}
