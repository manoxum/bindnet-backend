package recovery

import (
	"strings"
	"testing"
)

func TestCodesAreUniqueAndTolerant(t *testing.T) {
	codes, digests, err := New()
	if err != nil || len(codes) != Count || len(digests) != Count {
		t.Fatal(len(codes), err)
	}
	seen := map[string]bool{}
	for i, code := range codes {
		if seen[digests[i]] || strings.Contains(digests[i], strings.ReplaceAll(code, "-", "")) {
			t.Fatal("codigo repetido ou guardado em claro")
		}
		seen[digests[i]] = true
		typed := " " + strings.ToLower(strings.ReplaceAll(code, "-", " ")) + " "
		if got, ok := Digest(typed); !ok || got != digests[i] {
			t.Errorf("%q nao foi reconhecido", typed)
		}
	}
	for _, text := range []string{"", "123456", codes[0][:14], codes[0] + "A", strings.Repeat("U", 16), "é"} {
		if _, ok := Digest(text); ok {
			t.Errorf("aceite como codigo: %q", text)
		}
	}
}
