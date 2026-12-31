package testboard

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	maxComputer    = 80
	maxDescription = 20_000
	// csrfHeader obriga um pedido de outra origem a passar pelo preflight, que
	// o backend nao aceita: um formulario alheio nao consegue gravar aqui.
	csrfHeader = "X-Bindnet-Testboard"
)

var errBadRequest = errors.New("pedido inválido: indique o ponto e o resultado (texto até 20 mil caracteres)")

// receive le o formulario parte a parte e devolve o resultado, ja com os anexos no disco.
func receive(parts *multipart.Reader, dir string, result *Result, room int64) error {
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if part.FormName() == "files" {
			file, err := writeAttachment(dir, len(result.Files), part.FileName(), part, room)
			if err != nil {
				return err
			}
			room -= file.Size
			result.Files = append(result.Files, file)
			continue
		}
		value, err := io.ReadAll(io.LimitReader(part, 4*maxDescription+1))
		if err != nil {
			return err
		}
		text := strings.TrimSpace(strings.ToValidUTF8(string(value), ""))
		switch part.FormName() {
		case "result":
			result.Result = text
		case "computer":
			result.Computer = strings.Join(strings.Fields(text), " ")
		case "description":
			result.Description = text
		}
	}
}

func (b *board) submit(w http.ResponseWriter, r *http.Request) {
	item := r.URL.Query().Get("item")
	if r.Header.Get(csrfHeader) == "" || !b.known(item) {
		http.Error(w, errBadRequest.Error(), http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxResultBytes+(1<<20))
	parts, err := r.MultipartReader()
	if err != nil {
		http.Error(w, errBadRequest.Error(), http.StatusBadRequest)
		return
	}
	var id [8]byte
	_, _ = rand.Read(id[:])
	result := Result{ID: hex.EncodeToString(id[:]), Item: item, At: time.Now().UTC()}
	dir := b.store.attachmentDir(result.ID)
	saved := false
	b.store.mu.Lock()
	defer func() {
		b.store.mu.Unlock()
		if !saved {
			_ = os.RemoveAll(dir)
		}
	}()
	history, err := b.store.results()
	if err != nil {
		fail(w, "ler o historico", err)
		return
	}
	if err := os.MkdirAll(b.store.dir, 0o700); err != nil {
		fail(w, "preparar a pasta", err)
		return
	}
	err = receive(parts, dir, &result, min(maxResultBytes, maxStorageBytes-used(history)))
	var oversize *http.MaxBytesError
	switch {
	case errors.Is(err, errTooLarge) || errors.As(err, &oversize):
		http.Error(w, errTooLarge.Error(), http.StatusRequestEntityTooLarge)
		return
	case err != nil:
		fail(w, "receber o resultado", err)
		return
	case outcomes[result.Result] == "" || len([]rune(result.Computer)) > maxComputer || len([]rune(result.Description)) > maxDescription:
		http.Error(w, errBadRequest.Error(), http.StatusBadRequest)
		return
	}
	if err := b.store.save(append(history, result)); err != nil {
		fail(w, "guardar o resultado", err)
		return
	}
	saved = true
	writeJSON(w, result)
}
