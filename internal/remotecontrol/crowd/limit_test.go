package crowd

import "testing"

func TestBrokenLimitIsNotNoLimit(t *testing.T) {
	for text, want := range map[string]int{"3": 3, "0": 0, "32": 32, "": Default, "-1": Default, "33": Default, "muitas": Default} {
		if got := parse(text); got != want {
			t.Errorf("%q: %d, devia ser %d", text, got, want)
		}
	}
}
