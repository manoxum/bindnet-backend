package testboard

import (
	"archive/zip"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (b *board) markdown(w http.ResponseWriter, _ *http.Request) {
	results, err := b.store.results()
	if err != nil {
		fail(w, "ler o historico", err)
		return
	}
	attach(w, "bindnet-testes.md", "text/markdown; charset=utf-8")
	_, _ = io.WriteString(w, report(b.areas, results, time.Now()))
}

// archive entrega o Markdown e os anexos num zip, escrito em fluxo.
func (b *board) archive(w http.ResponseWriter, _ *http.Request) {
	results, err := b.store.results()
	if err != nil {
		fail(w, "ler o historico", err)
		return
	}
	attach(w, "bindnet-testes.zip", "application/zip")
	out := zip.NewWriter(w)
	if err := b.pack(out, results); err != nil {
		log.Printf("[backend] painel de testes, zip incompleto: %v", err)
		// Sem fechar o zip: a descarga fica invalida em vez de parecer completa.
		return
	}
	if err := out.Close(); err != nil {
		log.Printf("[backend] painel de testes, zip incompleto: %v", err)
	}
}

func (b *board) pack(out *zip.Writer, results []Result) error {
	entry, err := out.Create("bindnet-testes.md")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(entry, report(b.areas, results, time.Now())); err != nil {
		return err
	}
	for _, result := range results {
		for _, file := range result.Files {
			source, err := os.Open(filepath.Join(b.store.attachmentDir(result.ID), file.Stored))
			if err != nil {
				return err
			}
			entry, err := out.Create(attachmentPath(result, file))
			if err == nil {
				_, err = io.Copy(entry, source)
			}
			source.Close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}
