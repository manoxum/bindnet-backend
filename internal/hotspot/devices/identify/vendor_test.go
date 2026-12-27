package identify

import (
	"strings"
	"testing"
)

func TestParseOUIStreamsAndSkipsPrivate(t *testing.T) {
	data := "Registry,Assignment,Organization Name\nMA-L,aabbcc,Acme\nMA-L,ddeeff,Private\nx,y\n"
	vendors, err := parseOUI(strings.NewReader(data))
	if err != nil || len(vendors) != 1 || vendors["AABBCC"] != "Acme" {
		t.Fatalf("%v %v", vendors, err)
	}
	if _, err := parseOUI(strings.NewReader("a,b\n\"partido")); err == nil {
		t.Fatal("CSV partido tem de dar erro")
	}
}
