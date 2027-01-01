package remotecontrol

import (
	"context"
	"testing"

	"bindnet/backend/internal/permissions"
	"bindnet/backend/internal/remotecontrol/users"
	"bindnet/backend/internal/remotecontrol/users/agreement"
)

// O que um utilizador abre vale so o que o acordo dele da, e acaba quando ele deixa de o ter.
func TestASessionFollowsTheAgreementOfWhoOpenedIt(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	watcher := users.Input{Name: "Suporte", Enabled: true, Password: "senha-de-quem-ve-1", AnyNode: true, Agreement: users.OwnAgreement,
		Own: agreement.Choices{agreement.Pointer: permissions.Off, agreement.Display: permissions.On}}
	saved, err := b.SaveUser(ctx, "", watcher)
	if err != nil {
		t.Fatal(err)
	}
	owner := users.Input{Name: "Marta", Enabled: true, Password: "senha-de-quem-mexe-2", Nodes: []string{pairID}, Agreement: users.FollowsStandard}
	marta, err := b.SaveUser(ctx, "", owner)
	if err != nil {
		t.Fatal(err)
	}
	full := Terms{Mode: ModeSend, Screen: true}
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend}, watcher.Password); err == nil {
		t.Fatal("quem só vê abriu o controle sem ecrã")
	}
	if _, err := a.Enter(ctx, pairID, full, watcher.Password); err != nil {
		t.Fatal(err)
	}
	if got := node(t, b); got.State != StateActive || !got.ViewOnly || !got.Screen {
		t.Fatalf("%+v", got)
	}
	if got := node(t, b.Displays()); got.State != StateActive {
		t.Fatalf("o acordo dele dá também o ecrã externo: %+v", got)
	}
	// Suspender encerra os dois tipos de sessao.
	watcher.Enabled, watcher.Password = false, ""
	if _, err := b.SaveUser(ctx, saved.ID, watcher); err != nil {
		t.Fatal(err)
	}
	if node(t, b).State != StateEnded || node(t, b.Displays()).State != StateEnded {
		t.Fatal("a sessão de quem foi suspenso continuou")
	}
	// Outro utilizador do mesmo no volta a poder mexer.
	_, _ = a.End(ctx, pairID)
	if _, err := a.Request(ctx, pairID, full, owner.Password); err != nil {
		t.Fatal(err)
	}
	if got := node(t, b); got.State != StateActive || got.ViewOnly {
		t.Fatalf("%+v", got)
	}
	if _, err := a.Displays().Request(ctx, pairID, Terms{Mode: ModeSend}, owner.Password); err == nil {
		t.Fatal("usou este ecrã como monitor sem o acordo o dar")
	}
	// Mudar o nome nao mexe na sessao; tirar o ecra no acordo padrao encerra-a.
	owner.Name, owner.Password = "Marta Sousa", ""
	if _, err := b.SaveUser(ctx, marta.ID, owner); err != nil || node(t, b).State != StateActive {
		t.Fatal("mudar o nome encerrou a sessão", err)
	}
	if err := b.SaveStandard(ctx, agreement.Choices{agreement.Screen: permissions.Off}); err != nil {
		t.Fatal(err)
	}
	if node(t, b).State != StateEnded {
		t.Fatal("a sessão ficou com mais do que o acordo dá")
	}
	// O que o dono aceita a mao nao e de ninguem: apagar utilizadores nao o encerra.
	_, _ = a.End(ctx, pairID)
	agree(t, a, b, ModeSend)
	if err := b.DeleteUser(ctx, marta.ID); err != nil || node(t, b).State != StateActive {
		t.Fatal(err, node(t, b).State)
	}
}
