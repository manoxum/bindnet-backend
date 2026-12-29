package api

import (
	"context"
	"database/sql"
	"testing"

	"bindnet/backend/internal/folders"
)

func terms(t *testing.T, db *sql.DB) (write bool, minutes int, limited bool) {
	t.Helper()
	if err := db.QueryRow(`SELECT write, minutes, expires_at IS NOT NULL FROM mesh_folders WHERE id = $1`, shareID).Scan(&write, &minutes, &limited); err != nil {
		t.Fatal(err)
	}
	return write, minutes, limited
}

func TestChangingTheTermsOfAFolder(t *testing.T) {
	r, ctx := ready(t), context.Background()
	r.online(true)
	run(t, r.b.db, `UPDATE mesh_pairings SET channels = '{}'`)
	run(t, r.a.db, `UPDATE mesh_folders SET write = true`)
	conn, err := r.connect(t)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	hour := 60
	if _, err := r.a.folders.SetTerms(ctx, shareID, false, &hour); err != nil {
		t.Fatal(err)
	}
	if write, minutes, limited := terms(t, r.a.db); write || minutes != 60 || !limited {
		t.Fatal("o dono nao guardou o que tirou", write, minutes, limited)
	}
	if !closed(conn) {
		t.Fatal("a pasta continuou aberta depois de o dono tirar direitos")
	}
	if _, err := r.b.folders.SetTerms(ctx, shareID, true, nil); err == nil {
		t.Fatal("quem usa a pasta mudou o que pode fazer")
	}

	p, err := r.b.pairings.LiveByID(ctx, pairID)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.b.folders.Receive(ctx, p, folders.Message{Action: "terms", ShareID: shareID, Write: true, Minutes: -1}); err != nil {
		t.Fatal(err)
	}
	if write, minutes, _ := terms(t, r.b.db); !write || minutes != 0 {
		t.Fatal("quem usa nao soube do que mudou", write, minutes)
	}
	owner, err := r.a.pairings.LiveByID(ctx, pairID)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.a.folders.Receive(ctx, owner, folders.Message{Action: "terms", ShareID: shareID, Write: true}); err == nil {
		t.Fatal("o outro no mudou as permissoes de uma pasta do dono")
	}
}
