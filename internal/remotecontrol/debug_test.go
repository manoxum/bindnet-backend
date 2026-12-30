package remotecontrol

import (
	"testing"
	"time"
)

func TestDebugAskExpiresAndNeverRepeats(t *testing.T) {
	var asks debugAsks
	now := time.UnixMilli(1_000_000)
	if asks.ask("a", now) != nil {
		t.Fatal("sem pedido nao ha nada")
	}
	asks.put("a", true, now)
	first := *asks.ask("a", now)
	asks.put("a", false, now)
	second := *asks.ask("a", now.Add(debugLife))
	if !first.On || second.On || second.At <= first.At {
		t.Fatalf("pedidos: %+v %+v", first, second)
	}
	if asks.ask("b", now) != nil || asks.ask("a", now.Add(debugLife+time.Second)) != nil {
		t.Fatal("um pedido velho ou de outro no nao vai")
	}
}
