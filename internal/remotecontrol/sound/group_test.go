package sound

import "testing"

func TestOnlyPlainNames(t *testing.T) {
	node := "00112233-4455-6677-8899-aabbccddeeff"
	good := Group{Enabled: true, Outputs: []string{"alsa_output.pci-0000_00_1f.3.HiFi__Speaker__sink", "bluez_output.95:05:BB:28:0A:2C"}, Nodes: []string{node}}
	if !good.valid() || !(Group{}).valid() {
		t.Error("uma escolha normal foi recusada")
	}
	for _, bad := range []Group{
		{Outputs: []string{`x" } ] }`}}, {Outputs: []string{"a\nb"}}, {Outputs: []string{""}}, {Outputs: []string{"a", "a"}},
		{Nodes: []string{"../x"}}, {Nodes: []string{node, node}}, {Outputs: make([]string, maxTargets+1)},
	} {
		if bad.valid() {
			t.Errorf("aceitou %+v", bad)
		}
	}
}
