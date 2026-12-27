package remotecontrol

import (
	"context"
	"testing"

	"bindnet/backend/internal/pairing"
)

// Sem o emparelhamento aceite pelos dois lados nao ha senha; depois, nova ou ja criada.
func TestPasswordOnlyAfterTrust(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	input := PasswordInput{Name: "Casa", Password: "senha-da-casa", Screen: true, Nodes: []string{pairID}}
	pa.state = pairing.StatePendingOut
	if _, err := a.SetPassword(ctx, pairID, input.Password, true); err == nil {
		t.Fatal("senha definida antes de haver confianca")
	}
	if _, err := a.SavePassword(ctx, "", input); err == nil {
		t.Fatal("senha central ligada antes de haver confianca")
	}
	saved, err := a.SavePassword(ctx, "", PasswordInput{Name: "Casa", Password: input.Password, Screen: true})
	if err != nil {
		t.Fatal(err)
	}
	pa.state = pairing.StateActive
	if _, err := a.SavePassword(ctx, saved.ID, PasswordInput{Name: "Casa", Screen: true, Nodes: []string{pairID}}); err != nil {
		t.Fatal(err)
	}
	if got := node(t, a); !got.Password || got.PasswordID != saved.ID {
		t.Fatalf("%+v", got)
	}
	// Mudar o nome de uma senha ja ligada nao depende de o no continuar valido.
	pa.state = pairing.StatePendingOut
	if _, err := a.SavePassword(ctx, saved.ID, PasswordInput{Name: "Casa nova", Screen: true, Nodes: []string{pairID}}); err != nil {
		t.Fatal(err)
	}
}
