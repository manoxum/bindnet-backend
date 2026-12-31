package rows

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// Os bytes saem como o json_agg do PostgreSQL os escreve, e voltam iguais.
func TestBytesUsePostgresForm(t *testing.T) {
	ctx := context.Background()
	a, b := source(t), source(t)
	for _, create := range []string{`CREATE TABLE blobs (id TEXT PRIMARY KEY, data BLOB)`} {
		exec(t, a, create)
		exec(t, b, create)
	}
	exec(t, a, `INSERT INTO blobs (id, data) VALUES ('a', $1), ('b', NULL)`, []byte{0, 1, 0xff})
	var out bytes.Buffer
	if err := WriteJSON(ctx, a, "blobs", "", &out); err != nil || !strings.Contains(out.String(), `"\\x0001ff"`) {
		t.Fatalf("%s %v", out.String(), err)
	}
	if err := ReadJSON(ctx, b, "blobs", &out); err != nil {
		t.Fatal(err)
	}
	columns, err := Describe(ctx, a, "blobs")
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(ctx, a, b, "blobs", columns); err != nil {
		t.Fatal(err)
	}
	if ReadJSON(ctx, b, "blobs", strings.NewReader(`[{"id":"c","data":"00"}]`)) == nil {
		t.Fatal("bytes noutra forma tem de ser recusados")
	}
}
