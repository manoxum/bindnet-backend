package stun

import (
	"encoding/hex"
	"testing"
)

// O exemplo da RFC 5769 (2.2); cortado ou de outra pergunta, nao vale nem rebenta.
func TestReadsTheAnswerOfTheStandard(t *testing.T) {
	packet, _ := hex.DecodeString("0101003c2112a442b7e7a701bc34d686fa87dfae8022000b7465737420766563746f7220002000080001a147e112a643" +
		"000800142b91f599fd9e90c38c7489f92af9ba53f06be7d780280004c07d4c96")
	id := append([]byte{}, packet[8:20]...)
	if found, ok := Mapped(packet, id); !ok || found.String() != "192.0.2.1:32853" {
		t.Fatal(found, ok)
	}
	for cut := range packet {
		if _, ok := Mapped(packet[:cut], id); ok {
			t.Fatal(cut)
		}
	}
	if _, ok := Mapped(packet, make([]byte, 12)); ok {
		t.Fatal("aceitou a resposta a outra pergunta")
	}
}
