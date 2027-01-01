package via

import (
	"net"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
)

func TestOnlyCleanQuestionsPass(t *testing.T) {
	id, nonce := bindnetid.Of(strings.Repeat("a", 32)), strings.Repeat("0", 32)
	good := ask{Want: id, Nonce: nonce, Hops: 99}
	if err := good.clean(); err != nil || good.Hops != maxHops {
		t.Fatal("os saltos nao ficaram limitados", good.Hops, err)
	}
	for name, bad := range map[string]ask{
		"sem ID":             {Nonce: nonce},
		"ID com outra coisa": {Want: id + "\n", Nonce: nonce + "x"},
		"sem nonce":          {Want: id},
		"saltos negativos":   {Want: id, Nonce: nonce, Hops: -1},
	} {
		if bad.clean() == nil {
			t.Error("passou:", name)
		}
	}
}

// Uma linha sem fim, ou quem nunca fala, nao prende este no.
func TestHearHasLimits(t *testing.T) {
	for name, text := range map[string]string{"sem fim": strings.Repeat("x", 2*maxLine), "nao e JSON": "ola\n", "calado": ""} {
		here, there := net.Pipe()
		go func() { _, _ = there.Write([]byte(text)) }()
		var got ask
		if hear(here, 200*time.Millisecond, &got) == nil {
			t.Error("aceitou:", name)
		}
		here.Close()
		there.Close()
	}
}

func TestLimits(t *testing.T) {
	var l limits
	if !l.fresh("a") || l.fresh("a") || !l.fresh("b") {
		t.Fatal("a pergunta que da a volta nao se reconhece")
	}
	for i := range perMinute + 1 {
		if l.allow("um") != (i < perMinute) {
			t.Fatal("limite por minuto", i)
		}
	}
	if !l.allow("outro") {
		t.Fatal("um no gastou a vez de outro")
	}
	for range perPeer {
		if !l.take("um") || !l.take("dois") {
			t.Fatal("recusou antes do limite")
		}
	}
	if l.take("tres") {
		t.Fatal("levou ligacoes a mais")
	}
	if l.give("um"); l.take("dois") {
		t.Fatal("um no so ficou com mais do que a parte dele")
	}
	if !l.take("um") {
		t.Fatal("o lugar nao voltou")
	}
}
