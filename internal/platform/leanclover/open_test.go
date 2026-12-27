package leanclover

import (
	"testing"

	"github.com/ostafen/clover"
)

func insert(t *testing.T, db *clover.DB, value string) {
	t.Helper()
	doc := clover.NewDocument()
	doc.Set("value", value)
	if _, err := db.InsertOne("c", doc); err != nil {
		t.Fatal(err)
	}
}

func TestReadsDataWrittenWithDefaultOptions(t *testing.T) {
	dir := t.TempDir()
	old, err := clover.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.CreateCollection("c"); err != nil {
		t.Fatal(err)
	}
	insert(t, old, "antigo")
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	insert(t, db, "novo")
	docs, err := db.Query("c").FindAll()
	if err != nil || len(docs) != 2 {
		t.Fatalf("%d documentos, erro %v", len(docs), err)
	}
}

// Falha numa atualizacao da CloverDB que mude o campo que aqui se preenche.
func TestEngineStillHasDatabaseField(t *testing.T) {
	config := &clover.Config{}
	if err := clover.InMemoryMode(false)(config); err != nil {
		t.Fatal(err)
	}
	if _, ok := databaseField(config.Storage); !ok {
		t.Fatal("a CloverDB mudou: rever leanclover")
	}
}
