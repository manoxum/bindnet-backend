package embedded

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A copia mostra o instante em que comecou, e gravar durante ela nao espera.
func TestViewIsCoherentWhileWriting(t *testing.T) {
	areas := open(t, source(t), filepath.Join(t.TempDir(), "x.db"), ModeOn)
	defer areas.Close()
	view, err := areas.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := areas.For("snx").ExecContext(ctx, `INSERT INTO snx_access (mac) VALUES ('02:00:00:00:00:02')`); err != nil {
		t.Fatalf("a copia bloqueou a escrita: %v", err)
	}
	var out bytes.Buffer
	if err := view.WriteTable(context.Background(), "snx_access", "", &out); err != nil {
		t.Fatal(err)
	}
	view.Close()
	var rows []map[string]any
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 1 || rows[0]["mac"] != mac {
		t.Fatalf("%v, %v", rows, err)
	}
	filtered, err := areas.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err = filtered.WriteTable(context.Background(), "snx_access", "FALSE", &out)
	filtered.Close()
	if err != nil || out.String() != "[]" {
		t.Fatalf("o filtro da copia nao valeu: %s (%v)", out.String(), err)
	}
	if count(t, areas.For("snx"), "snx_access") != 2 {
		t.Fatal("a escrita perdeu-se")
	}
}

func TestBrokenBackupRestoresNothing(t *testing.T) {
	areas := open(t, source(t), filepath.Join(t.TempDir(), "x.db"), ModeOn)
	defer areas.Close()
	for _, data := range []string{``, `{}`, `[{"mac":"a"}`, `[{"mac":1}]`, `[{"outra":1}]`, `[{"mac":"a","created_at":"ontem"}]`, `[{"mac":null}]`, `[1]`} {
		restore, err := areas.BeginRestore(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if restore.Table(context.Background(), "snx_access", strings.NewReader(data)) == nil {
			t.Fatalf("%q devia falhar", data)
		}
		restore.Rollback()
		if count(t, areas.For("snx"), "snx_access") != 1 {
			t.Fatalf("%q mexeu nos dados", data)
		}
	}
}
