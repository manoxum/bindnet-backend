package sites

import (
	"strings"
	"testing"
)

// Um site comum apaga o que o cliente disser sobre por onde entrou: senao quem
// tem um token escolhia o meio com que e julgado.
func TestTheClientNeverChoosesTheEntrance(t *testing.T) {
	for entrance, want := range map[string][2]string{"": {`""`, `""`}, "direct": {"1", "direct"}, "gateway": {"1", "gateway"}} {
		block := AuthorizeLocation("$host", entrance)
		if !strings.Contains(block, "X-Bindnet-Via-Gateway "+want[0]+";") || !strings.Contains(block, "X-Bindnet-Entrance "+want[1]+";") {
			t.Errorf("entrada %q:\n%s", entrance, block)
		}
	}
}
