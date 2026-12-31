package domainfile

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckRefusesADamagedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ads.bnbl")
	if _, err := Write(path, feed("a.test", "b.test")); err != nil {
		t.Fatal(err)
	}
	good, err := os.ReadFile(path)
	if err != nil || Check(path) != nil {
		t.Fatalf("%v %v", err, Check(path))
	}
	for name, change := range map[string]func([]byte) []byte{
		"vazio":   func([]byte) []byte { return nil },
		"marca":   func(d []byte) []byte { d[0] = 'X'; return d },
		"cortado": func(d []byte) []byte { return d[:len(d)-1] },
		"bits":    func(d []byte) []byte { d[len(magic)+saltSize] = 63; return d },
		"indice":  func(d []byte) []byte { binary.BigEndian.PutUint32(d[headerSize:], 9); return d },
	} {
		if err := os.WriteFile(path, change(append([]byte{}, good...)), 0o600); err != nil {
			t.Fatal(err)
		}
		if Check(path) == nil {
			t.Errorf("%s: passou", name)
		}
	}
}
