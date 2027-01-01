package api

import (
	"testing"
	"time"

	"bindnet/backend/internal/folders"
	"bindnet/backend/internal/permissions"
)

func (s *side) allow(t *testing.T, key, value string) {
	t.Helper()
	if err := permissions.Save(t.Context(), s.db, pairID, false, permissions.Choices{key: value}); err != nil {
		t.Fatal(err)
	}
	s.folders.PermissionsChanged()
}

func (s *side) only(t *testing.T) folders.Folder {
	t.Helper()
	list, _, err := s.folders.All(t.Context())
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	return list[0]
}

// O outro no tem de saber que e uma unidade: sem isso nunca a montava sozinho.
func TestAUnitIsOfferedAsOneAndFollowsTheAgreement(t *testing.T) {
	r, ctx := newRig(t), t.Context()
	r.online(true)
	owner, guest := r.b, r.a // neste ensaio só B chama A
	offer := asked(folders.Folder{ID: shareID, PairingID: pairID, Name: "PEN", Removable: true, Gateway: true})
	guest.allow(t, "folders", permissions.Off)
	if _, err := owner.folders.Offer(ctx, asked(folders.Folder{ID: shareID, PairingID: pairID, Name: "DISCO", Removable: true})); err == nil {
		t.Fatal("ofereceu uma unidade a quem as tem desligadas")
	}
	guest.allow(t, "folders", permissions.On)
	guest.allow(t, permissions.FoldersOffer, permissions.Off)
	if _, err := owner.folders.Offer(ctx, asked(folders.Folder{ID: shareID, PairingID: pairID, Name: "Fotos"})); err == nil {
		t.Fatal("ofereceu uma pasta a quem não as quer")
	}
	if _, err := owner.folders.Offer(ctx, asked(folders.Folder{ID: shareID, PairingID: pairID, Name: "Fotos", Removable: true})); err == nil {
		t.Fatal("bastou dizer que era uma unidade para passar")
	}
	guest.allow(t, permissions.FoldersOffer, permissions.On)
	if _, err := owner.folders.Offer(ctx, offer); err != nil {
		t.Fatal(err)
	}
	if got := guest.only(t); !got.Removable || got.State != folders.StatePendingIn || got.Gateway {
		t.Fatalf("%+v", got)
	}
	run(t, guest.db, `UPDATE mesh_folders SET state = 'active', linked = true`)
	guest.allow(t, permissions.DrivesMount, permissions.Off)
	for limit := time.Now().Add(5 * time.Second); guest.only(t).State != folders.StateEnded; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatal("desligar as unidades deste nó não as retirou")
		}
	}
}

func TestTheProgramLearnsTheAgreement(t *testing.T) {
	r := newRig(t)
	terms := func() folders.DriveTerms {
		view, err := r.a.folders.WaitAgent(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		return view.Drives[pairID]
	}
	if got := terms(); got.Share != permissions.Ask || !got.Mount {
		t.Fatalf("sem ninguém escolher nada se partilha: %+v", got)
	}
	r.a.allow(t, permissions.DrivesShare, permissions.Read)
	if got := terms(); got.Share != permissions.Read {
		t.Fatalf("%+v", got)
	}
	r.a.allow(t, "drives", permissions.Off)
	if got := terms(); got.Share != permissions.Off || got.Mount {
		t.Fatalf("o grupo desligado fecha tudo: %+v", got)
	}
}
