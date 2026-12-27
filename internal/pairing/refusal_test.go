package pairing

import (
	"net/http"
	"testing"

	"bindnet/backend/internal/pairing/sealed/sealedtest"
)

// Uma recusa so para tudo quando e mesmo do outro no e vale por qualquer caminho.
func TestOnlyAFinalRefusalStops(t *testing.T) {
	authority := sealedtest.New(t)
	near, internet := newFar(t, authority), newFar(t, authority)
	lan(t, near)
	s := NewService(nil, "", nil)
	s.SetDirect(overInternet{to: internet})
	near.status, near.final = http.StatusGone, true
	if _, err := dialAny(s, authority, "198.51.100.1:8531"); PeerStatus(err) != http.StatusGone || internet.asked.Load() != 0 {
		t.Fatal(err, internet.asked.Load())
	}
	// Este meio nao, ou outro servidor que ficou com o endereco.
	near.status, near.final = http.StatusForbidden, false
	if _, err := dialAny(s, authority, "198.51.100.1:8531"); err != nil || internet.asked.Load() != 1 {
		t.Fatal(err, internet.asked.Load())
	}
}

// Um endereco que ja e de outro servidor (outra CA) nao recebe nada e fica para o
// fim: o pedido segue pelo caminho seguinte e os proximos ja nao caem nele.
func TestAnotherServerAtAnOldAddressGetsNothing(t *testing.T) {
	authority := sealedtest.New(t)
	wrong, internet := newFar(t, sealedtest.New(t)), newFar(t, authority)
	lan(t, wrong)
	s := NewService(nil, "", nil)
	s.SetDirect(overInternet{to: internet})
	if _, err := dialAny(s, authority, "198.51.100.1:8531"); err != nil || wrong.asked.Load() != 0 || internet.asked.Load() != 1 {
		t.Fatal(err, wrong.asked.Load(), internet.asked.Load())
	}
	if _, resting := s.e.Node.Ways.LAN.Split([]string{"198.51.100.1:8531"}); len(resting) != 1 {
		t.Fatal("o endereco errado continuava em primeiro")
	}
}

// As rotas publicas do par (status, changed, ...) nao podem entrar em conflito
// no ServeMux (um padrao sobreposto faz o backend entrar em panico no arranque).
func TestRegisterRoutesHasNoConflicts(t *testing.T) {
	RegisterRoutes(http.NewServeMux(), nil, NewService(nil, "", nil), nil)
}
