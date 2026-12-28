package behind

import (
	"testing"

	"bindnet/backend/internal/pairing/media"
)

// Um par num endereco publico (portas abertas no router) nunca conta como rede local.
func TestAPublicAddressIsNotTheLocalNetwork(t *testing.T) {
	for _, c := range [][3]string{
		{media.Network, "192.168.12.9", media.Network}, {media.USB, "192.168.42.9", media.Network}, {media.Network, "127.0.0.1", media.Network},
		{media.Network, "203.0.113.7", media.Gateway}, {media.Network, "100.64.0.7", media.Gateway}, {media.Network, "2001:db8::7", media.Gateway},
		{media.Network, "", media.Gateway}, {media.P2P, "192.168.12.9", media.P2P}, {media.Gateway, "127.0.0.1", media.Gateway},
	} {
		if got := mediumOf(c[0], c[1]); got != c[2] {
			t.Errorf("%s de %s: %s", c[0], c[1], got)
		}
	}
}
