package permissions

import "testing"

func TestAClosedGroupClosesEverythingInside(t *testing.T) {
	chosen := Choices{DrivesShare: Write}
	if got := Level(false, chosen, DrivesShare); got != Write {
		t.Fatal(got)
	}
	for _, above := range []string{"drives", "folders"} {
		if got := Level(false, Choices{DrivesShare: Write, above: Off}, DrivesShare); got != Off {
			t.Fatal(above, got)
		}
	}
}

func TestNothingNewOpensByItself(t *testing.T) {
	for _, key := range []string{SystemHotspot, SystemFind, "inventada"} {
		if got := Level(true, nil, key); got != Off {
			t.Error(key, got)
		}
	}
	if Level(false, Choices{SystemHotspot: On}, SystemHotspot) != Off {
		t.Error("um computador não gere o hotspot")
	}
	if Level(false, nil, DrivesShare) != Ask || Level(false, Choices{DrivesShare: "tudo"}, DrivesShare) != Ask {
		t.Error("um valor estragado vale o de omissão")
	}
}

func TestApplyRefusesTheUnknown(t *testing.T) {
	for _, bad := range []Choices{{"x": On}, {DrivesShare: On}, {FilesReceive: Write}, {SystemFind: On}, {FilesReceive: Off, "x": Off}} {
		if _, err := Apply(false, nil, bad); err == nil {
			t.Error(bad)
		}
	}
	next, err := Apply(false, Choices{FilesShared: Off}, Choices{FilesShared: On, DrivesShare: Read})
	if err != nil || len(next) != 1 || next[DrivesShare] != Read {
		t.Fatal(next, err)
	}
}
