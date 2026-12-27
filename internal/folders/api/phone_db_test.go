package api

import (
	"net"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/protocol"
)

func bit(medium string) int32 {
	for at, name := range agentlink.MediaBits {
		if name == medium {
			return 1 << at
		}
	}
	return 0
}

// O celular abre a pasta pela sessao com o agente, que a entrega ao canal direto
// com o endereco deste computador. O gateway e regra da pasta, e o agente e o
// unico que diz por onde o celular veio.
func TestAPhoneOpensAFolderThroughTheAgent(t *testing.T) {
	r := ready(t)
	run(t, r.a.db, `UPDATE mesh_pairings SET mobile = true`)
	phone := pairing.Pairing{ID: pairID, SharedKey: sharedKey}
	open := func() int {
		conn, err := net.Dial("tcp", r.plain.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		stream, err := protocol.UpgradeOver(t.Context(), conn, phone, "/folder/"+shareID, relay.Upgrade, 15*time.Second)
		if err != nil {
			return pairing.PeerStatus(err)
		}
		stream.Close()
		return http.StatusSwitchingProtocols
	}
	for _, c := range []struct {
		name    string
		said    int32
		gateway bool
		want    int
	}{
		{"internet direta", bit(media.P2P), false, http.StatusSwitchingProtocols},
		{"gateway sem o dono o deixar", bit(media.Gateway), false, http.StatusMisdirectedRequest},
		{"gateway com o dono a deixar", bit(media.Gateway), true, http.StatusSwitchingProtocols},
		{"os dois ao mesmo tempo contam como gateway", bit(media.P2P) | bit(media.Gateway), false, http.StatusMisdirectedRequest},
		{"sem o agente, pela rede local que o Docker esconde", 0, false, http.StatusSwitchingProtocols},
		{"agente antigo", -1, true, http.StatusMisdirectedRequest},
	} {
		r.agent.Media.Store(c.said)
		r.gateway(t, c.gateway, c.gateway)
		if got := open(); got != c.want {
			t.Errorf("%s: %d, esperado %d", c.name, got, c.want)
		}
	}
	// O dono deixou de aceitar a internet direta.
	r.agent.Media.Store(bit(media.P2P))
	r.accept(t, r.a, media.Rules{Services: []string{media.Network}, Control: media.Default().Control, Display: media.Default().Display})
	if got := open(); got != http.StatusMisdirectedRequest {
		t.Error("internet direta por aceitar:", got)
	}
	// Nem a rede local, quando e ela que falta.
	r.agent.Media.Store(0)
	r.accept(t, r.a, media.Rules{Services: []string{media.P2P}, Control: media.Default().Control, Display: media.Default().Display})
	if got := open(); got != http.StatusMisdirectedRequest {
		t.Error("rede local por aceitar:", got)
	}
}
