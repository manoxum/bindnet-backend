package laps

import (
	"net/netip"
	"testing"
	"time"
)

// Enderecos de quem nos procura, que podem ser de terceiros, tem um teto total; um par
// perdido espalha as voltas, e nenhum deles gasta as de uma pessoa a espera.
func TestLapsAreLimited(t *testing.T) {
	var l Count
	now := time.Now()
	ip := func(i int) netip.Addr { return netip.AddrFrom4([4]byte{203, 0, 113, byte(i)}) }
	count := func(why Who, to func(int) netip.Addr, every time.Duration) (sent int) {
		for i := range 100 {
			if l.Allow(now.Add(time.Duration(i)*every), to(i), why) {
				sent++
			}
		}
		return sent
	}
	same := func(int) netip.Addr { return ip(200) }
	if sent := count(Stranger, ip, 0); sent != MaxStrange {
		t.Fatal("voltas a estranhos:", sent)
	}
	if sent := count(Introduced, ip, 0); sent != MaxStrange {
		t.Fatal("os estranhos gastaram as voltas de quem a malha apresentou:", sent)
	}
	if sent := count(Known, same, 0); sent != 1 {
		t.Fatal("as voltas a um par perdido nao ficaram espalhadas:", sent)
	}
	if sent := count(Person, same, 0); sent != Most[Person] {
		t.Fatal("voltas de uma pessoa:", sent)
	}
	if !l.Allow(now.Add(PerHour), ip(1), Stranger) {
		t.Fatal("a hora seguinte nao recomeca")
	}
}
