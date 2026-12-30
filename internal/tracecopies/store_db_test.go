package tracecopies

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/blobstore"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// So numa base descartavel com a migracao trace_copies: apaga as duas tabelas.
func TestCopiesExpireAndFit(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, blobs := context.Background(), blobstore.New(t.TempDir())
	for _, query := range []string{`DELETE FROM trace_copies`, `DELETE FROM trace_copy_config`} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := load(ctx, db); err != nil || got.Enabled || got.KeepHours != 24 || got.MaxFileMB != 50 || got.MaxTotalMB != 1024 {
		t.Fatalf("%+v %v", got, err)
	}
	on := Defaults()
	on.Enabled, on.MaxTotalMB, on.Extensions = true, 1, []string{"bin", "txt"}
	for range 2 {
		if err := save(ctx, db, on); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := load(ctx, db); err != nil || !got.Enabled || len(got.Extensions) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	s := New(db, blobs)
	s.use(on)
	add := func(key string, size int, at time.Duration, life time.Duration) string {
		t.Helper()
		if err := blobs.Put(bucket, refOf("f", key), strings.NewReader(strings.Repeat("x", size))); err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		if err := s.insert(ctx, Copy{Ref: refOf("f", key), Name: key, Size: int64(size), Direction: "in", CreatedAt: now.Add(at), ExpiresAt: now.Add(life)}); err != nil {
			t.Fatal(err)
		}
		return refOf("f", key)
	}
	old := add("antiga", 700<<10, -time.Hour, time.Hour)
	gone := add("expirada", 10, 0, -time.Second)
	recent := add("nova", 700<<10, 0, time.Hour)
	if _, _, err := s.Open(ctx, gone); !errors.Is(err, ErrGone) {
		t.Fatal("abriu uma expirada", err)
	}
	if err := blobs.Put(bucket, "orfao", strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	s.refresh(ctx)
	found, total, err := s.List(ctx)
	if err != nil || len(found) != 1 || found[0].Ref != recent || total != 700<<10 {
		t.Fatalf("%+v %d %v", found, total, err)
	}
	if keys, _ := blobs.Keys(bucket); len(keys) != 1 || keys[0] != recent {
		t.Fatal("ficheiros a mais", keys, old)
	}
	_, file, err := s.Open(ctx, recent)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	if err := s.Erase(ctx); err != nil {
		t.Fatal(err)
	}
	if keys, _ := blobs.Keys(bucket); len(keys) != 0 {
		t.Fatal(keys)
	}
}
