package tracecopies

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"bindnet/backend/internal/blobstore"
	"bindnet/backend/internal/trace"
)

func TestWhatIsKept(t *testing.T) {
	s := Defaults()
	if s.wants("a.txt", 10) {
		t.Fatal("desligada por omissao")
	}
	s.Enabled = true
	if !s.wants("a.txt", 50<<20) || s.wants("a.txt", 50<<20+1) || s.wants("a.txt", 0) {
		t.Fatal("limite por ficheiro")
	}
	s.FilterMode, s.Extensions = "only", []string{"pdf"}
	if !s.wants("A.PDF", 1) || s.wants("a.txt", 1) || s.wants("pdf", 1) {
		t.Fatal("so as permitidas")
	}
	s.FilterMode = "except"
	if s.wants("a.pdf", 1) || !s.wants("a.txt", 1) {
		t.Fatal("menos as excluidas")
	}
	clean, err := normalize(Settings{KeepHours: 168, MaxFileMB: 1, MaxTotalMB: 1, FilterMode: "only", Extensions: []string{" .PDF", "pdf", ""}})
	if err != nil || len(clean.Extensions) != 1 || clean.Extensions[0] != "pdf" {
		t.Fatalf("%v %v", clean.Extensions, err)
	}
	clean.KeepHours = 169
	if _, err := normalize(clean); err == nil {
		t.Fatal("mais de 7 dias")
	}
}

func TestKeepGivesASecondName(t *testing.T) {
	blobs := blobstore.New(t.TempDir())
	if err := blobs.Put("files", "2026/a", strings.NewReader("conteudo")); err != nil {
		t.Fatal(err)
	}
	s := New(nil, blobs)
	ctx, ref := trace.WithRef(context.Background())
	s.Keep(ctx, "files", "2026/a", "a.txt", 8, "in")
	if ref.Value() != "" || len(s.queue) != 0 {
		t.Fatal("desligada guardou")
	}
	on := Defaults()
	on.Enabled = true
	s.use(on)
	s.Keep(ctx, "files", "2026/a", "a.txt", 8, "in")
	first := ref.Value()
	s.Keep(ctx, "files", "2026/a", "a.txt", 8, "out")
	if len(first) != 32 || ref.Value() != first {
		t.Fatal("o mesmo objeto tem a mesma referencia", first, ref.Value())
	}
	if err := blobs.Delete("files", "2026/a"); err != nil {
		t.Fatal(err)
	}
	file, err := blobs.Open(bucket, first)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if data, _ := io.ReadAll(file); !bytes.Equal(data, []byte("conteudo")) {
		t.Fatal("a copia perdeu o conteudo")
	}
}

// O que um envio paga a mais: nada desligada; ligada, um segundo nome.
func BenchmarkKeep(b *testing.B) {
	blobs := blobstore.New(b.TempDir())
	if err := blobs.Put("files", "a", bytes.NewReader(make([]byte, 1<<20))); err != nil {
		b.Fatal(err)
	}
	s := New(nil, blobs)
	ctx := context.Background()
	b.Run("desligada", func(b *testing.B) {
		for b.Loop() {
			s.Keep(ctx, "files", "a", "a.bin", 1<<20, "in")
		}
	})
	on := Defaults()
	on.Enabled = true
	s.use(on)
	b.Run("ligada", func(b *testing.B) {
		for b.Loop() {
			s.Keep(ctx, "files", "a", "a.bin", 1<<20, "in")
			b.StopTimer()
			<-s.queue
			_ = blobs.Delete(bucket, refOf("files", "a"))
			b.StartTimer()
		}
	})
	data := make([]byte, 1<<20)
	b.Run("gravar-1MB-para-comparar", func(b *testing.B) {
		for b.Loop() {
			if err := blobs.Put("files", "b", bytes.NewReader(data)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
