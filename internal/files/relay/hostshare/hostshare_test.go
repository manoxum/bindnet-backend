package hostshare

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bindnet/backend/internal/files/hostdir"
	"bindnet/backend/internal/files/relay/hub"
)

// fake responde a todas as consultas com o registo dado.
type fake struct{ row []driver.Value }

func (f fake) Connect(context.Context) (driver.Conn, error) { return f, nil }
func (f fake) Driver() driver.Driver                        { return nil }
func (f fake) Prepare(string) (driver.Stmt, error)          { return f, nil }
func (f fake) Close() error                                 { return nil }
func (f fake) Begin() (driver.Tx, error)                    { return nil, errors.New("sem") }
func (f fake) NumInput() int                                { return -1 }
func (f fake) Exec([]driver.Value) (driver.Result, error)   { return driver.RowsAffected(1), nil }
func (f fake) Query([]driver.Value) (driver.Rows, error)    { return &rows{row: f.row}, nil }

type rows struct {
	row  []driver.Value
	done bool
}

func (r *rows) Columns() []string { return []string{"id", "token", "path", "name", "kind", "public"} }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(to []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	copy(to, r.row)
	return nil
}

func folder(t *testing.T) hostdir.HostDir {
	root := t.TempDir()
	for name, content := range map[string]string{"p/a.txt": "conteudo", "p/.env": "segredo", "fora.txt": "x"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc", filepath.Join(root, "p/sistema")); err != nil {
		t.Fatal(err)
	}
	return hostdir.HostDir{Root: root}
}

func TestNothingOutsideTheFolder(t *testing.T) {
	host := folder(t)
	for _, rel := range []string{"..", "../x", "p/.env", ".env", "p/../.."} {
		if got, err := clean(rel); err == nil {
			t.Error("aceitou", rel, got)
		}
	}
	for _, rel := range []string{"p/sistema", "p/sistema/passwd"} {
		if root, _, err := open(host, rel, "folder"); err == nil {
			root.Close()
			t.Error("abriu", rel)
		}
	}
	root, entries, err := open(host, "p", "folder")
	if err != nil || len(entries) != 1 || entries[0].Path != "a.txt" {
		t.Fatal(entries, err)
	}
	root.Close()
}

func TestServesThroughTheRelay(t *testing.T) {
	relay := hub.New()
	db := sql.OpenDB(fake{row: []driver.Value{"0123456789abcdef", "t", "p", "p", "folder", false}})
	s := New(db, folder(t), relay)
	share, err := relay.Register(ClientID, "p", "folder", []hub.Entry{{Path: "a.txt", Size: 8}})
	if err != nil {
		t.Fatal(err)
	}
	s.db = sql.OpenDB(fake{row: []driver.Value{share.ID, share.Token, "p", "p", "folder", false}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go s.Run(ctx)
	for !relay.Online(share.ID) {
		time.Sleep(time.Millisecond)
	}
	transfer, err := relay.Pull(share.ID, hub.Entry{Path: "a.txt", Size: 8}, 2, 8)
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if _, err := relay.Stream(ctx, transfer, &got, nil); err != nil || got.String() != "nteudo" {
		t.Fatal(got.String(), err)
	}
}
