package naming

import "testing"

func TestShownNeverOpensAWayOut(t *testing.T) {
	for in, want := range map[string]string{"\u200e../x": "_../x", "\u200e/x": "_/x", "a\u202egpj.exe": "a_gpj.exe", "fotos/a.jpg": "fotos/a.jpg"} {
		if got := Shown(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
