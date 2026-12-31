package testboard

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFiles        = 8
	maxFileBytes    = 20 << 20
	maxResultBytes  = 50 << 20
	maxStorageBytes = 500 << 20
	maxNameBytes    = 120
)

var errTooLarge = errors.New("anexos acima do limite (8 ficheiros, 20 MB cada, 50 MB por resultado, 500 MB no total)")

// safeName reduz o nome recebido a um nome de ficheiro simples: sem pastas, sem
// ponto inicial e so com letras, algarismos e pontuacao inofensiva.
func safeName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" ._-()", r) {
			return r
		}
		return '_'
	}, strings.ToValidUTF8(name, "_"))
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	for len(name) > maxNameBytes {
		// Corta no principio para a extensao ficar.
		_, size := utf8.DecodeRuneInString(name)
		name = name[size:]
	}
	if name = strings.TrimLeft(name, ". "); name == "" {
		return "ficheiro"
	}
	return name
}

// writeAttachment passa o ficheiro para o disco sem o carregar em memoria.
func writeAttachment(dir string, position int, name string, body io.Reader, room int64) (Attachment, error) {
	if position >= maxFiles {
		return Attachment{}, errTooLarge
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Attachment{}, err
	}
	limit := min(int64(maxFileBytes), room)
	clean := safeName(name)
	stored := fmt.Sprintf("%d-%s", position+1, clean)
	file, err := os.OpenFile(filepath.Join(dir, stored), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Attachment{}, err
	}
	size, err := io.Copy(file, io.LimitReader(body, limit+1))
	if closing := file.Close(); err == nil {
		err = closing
	}
	if err == nil && size > limit {
		err = errTooLarge
	}
	return Attachment{Name: clean, Size: size, Stored: stored}, err
}
