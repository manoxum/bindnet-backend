package stun

import (
	"context"
	"encoding/hex"
	"net"
	"testing"
)

// O exemplo da RFC 5769 (2.2); cortado ou de outra pergunta, nao vale nem rebenta.
func TestReadsTheAnswerOfTheStandard(t *testing.T) {
	packet, _ := hex.DecodeString("0101003c2112a442b7e7a701bc34d686fa87dfae8022000b7465737420766563746f7220002000080001a147e112a643" +
		"000800142b91f599fd9e90c38c7489f92af9ba53f06be7d780280004c07d4c96")
	id := append([]byte{}, packet[8:20]...)
	if found, ok := mapped(packet, id); !ok || found.String() != "192.0.2.1:32853" {
		t.Fatal(found, ok)
	}
	for cut := range packet {
		if _, ok := mapped(packet[:cut], id); ok {
			t.Fatal(cut)
		}
	}
	if _, ok := mapped(packet, make([]byte, 12)); ok {
		t.Fatal("aceitou a resposta a outra pergunta")
	}
}

func TestKeepsThePortWhileSomeoneAsks(t *testing.T) {
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	go func() {
		in := make([]byte, 100)
		for {
			_, from, err := server.ReadFrom(in)
			if err != nil {
				return
			}
			seen := from.(*net.UDPAddr)
			ip, port := seen.IP.To4(), seen.Port^0x2112
			out := append([]byte{1, 1, 0, 12}, in[4:20]...)
			out = append(out, 0, 0x20, 0, 8, 0, 1, byte(port>>8), byte(port), ip[0]^0x21, ip[1]^0x12, ip[2]^0xA4, ip[3]^0x42)
			_, _ = server.WriteTo(out, from)
		}
	}()
	finder := &Finder{}
	first, err := finder.Find(context.Background(), server.LocalAddr().String())
	if err != nil || first != finder.conn.LocalAddr().String() {
		t.Fatal(first, err)
	}
	if again, err := finder.Find(context.Background(), server.LocalAddr().String()); err != nil || again != first {
		t.Fatal(again, err)
	}
	if off, err := finder.Find(context.Background(), ""); off != "" || err != nil || finder.conn != nil {
		t.Fatal("desligado tem de largar o socket", off, err)
	}
}
