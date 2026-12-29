package phones

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/punch"
)

func knockAt(at time.Time, n byte) (mine [16]byte) {
	binary.BigEndian.PutUint64(mine[:8], uint64(at.Unix()))
	mine[15] = n
	return mine
}

func TestOnlyThePairedPhoneIsHeard(t *testing.T) {
	const shared = "000102030405060708090a0b0c0d0e0f"
	from := netip.MustParseAddrPort("203.0.113.7:4000")
	key, _ := Key(shared)
	var book Book
	mine := knockAt(time.Now(), 1)
	if book.Knock(from, mine, punch.PhoneTag(key, mine)) {
		t.Fatal("sem emparelhamento nao se ouve ninguem")
	}
	book.Load(map[string]string{"um": shared})
	if !book.Knock(from, mine, punch.PhoneTag(key, mine)) || book.At(from) != "um" {
		t.Fatal("o telefone emparelhado nao foi ouvido")
	}
	if book.Knock(netip.MustParseAddrPort("198.51.100.9:5"), mine, punch.PhoneTag(key, mine)) {
		t.Fatal("a copia de uma batida foi aceite")
	}
	for name, at := range map[string]time.Time{"velha": time.Now().Add(-time.Hour), "do futuro": time.Now().Add(time.Hour)} {
		old := knockAt(at, 2)
		if book.Knock(from, old, punch.PhoneTag(key, old)) {
			t.Fatal(name)
		}
	}
	other := knockAt(time.Now(), 3)
	wrong, _ := Key("ff0102030405060708090a0b0c0d0e0f")
	if book.Knock(from, other, punch.PhoneTag(wrong, other)) {
		t.Fatal("outra chave foi aceite")
	}
	book.Load(nil)
	if book.At(from) != "" || book.Any() {
		t.Fatal("terminado o emparelhamento, o endereco ainda vale")
	}
}

func TestTheWindowClosesAndStaysClosed(t *testing.T) {
	var book Book
	book.Keep()
	if book.Showing() {
		t.Fatal("manter nao abre")
	}
	book.Open()
	book.Keep()
	if !book.Showing() {
		t.Fatal("aberta")
	}
	book.Close()
	book.Keep()
	if book.Showing() {
		t.Fatal("fechada voltou a abrir")
	}
}
