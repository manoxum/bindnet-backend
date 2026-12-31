package domainfile

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// golden e o ficheiro de "a.test" e "b.test" com o sal a zeros. O mesmo texto
// esta no teste do leitor (bindnet-worker/dns, internal/blocklist).
const golden = "424e424c0200000000000000000000000000000000000000000200000000000000021ca5f8c1ec3a3601"

func feed(domains ...string) func(func(string) error) error {
	return func(add func(string) error) error {
		for _, domain := range domains {
			if err := add(domain); err != nil {
				return err
			}
		}
		return nil
	}
}

func TestWriteMatchesTheReaderFormat(t *testing.T) {
	random := newSalt
	newSalt = func([]byte) error { return nil }
	t.Cleanup(func() { newSalt = random })
	path := filepath.Join(t.TempDir(), "ads.bnbl")
	count, err := Write(path, feed("b.test", "a.test", "b.test", ""))
	if err != nil || count != 2 {
		t.Fatalf("%d %v", count, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || hex.EncodeToString(data) != golden {
		t.Fatalf("%x %v", data, err)
	}
}

func TestFilesOfAFolderShareTheSalt(t *testing.T) {
	folder := t.TempDir()
	salts := []string{}
	for _, name := range []string{"ads.bnbl", "adult.bnbl"} {
		if _, err := Write(filepath.Join(folder, name), feed("a.test")); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		salts = append(salts, hex.EncodeToString(data[len(magic):len(magic)+saltSize]))
	}
	if salts[0] != salts[1] {
		t.Fatal(salts)
	}
}

func TestFailedDownloadKeepsThePreviousFile(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "ads.bnbl")
	if _, err := Write(path, feed("a.test")); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	failed := errors.New("ligacao caiu")
	_, err := Write(path, func(add func(string) error) error {
		_ = add("c.test")
		return failed
	})
	after, _ := os.ReadFile(path)
	left, _ := os.ReadDir(folder)
	if !errors.Is(err, failed) || string(before) != string(after) || len(left) != 2 { // a lista e o sal da pasta
		t.Fatalf("%v %d", err, len(left))
	}
}
