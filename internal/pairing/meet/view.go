package meet

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/model"
)

// Estados de um encontro, tal como o painel os mostra.
const (
	Seeking  = "seeking"  // a bater a porta do outro
	Sending  = "sending"  // ligados; o pedido vai a caminho
	Asked    = "asked"    // este no pediu, e o outro tem de aceitar
	Received = "received" // o outro pediu, e aceita-se aqui
	Linked   = "linked"   // ja estavam emparelhados: ha ligacao direta outra vez
	Failed   = "failed"
)

var (
	errNotP2P   = errors.New("o «Endereço P2P» é um IPv4 público e a porta que o outro Bindnet mostra, por exemplo 203.0.113.7:41822")
	errSelf     = errors.New("esse é o endereço P2P deste computador; cole o do outro")
	errTooMany  = errors.New("já anda à procura de outros Bindnets; espere ou cancele")
	errSilence  = "o outro Bindnet não respondeu em 5 minutos. Confirme que ele está atualizado, com a página do endereço P2P aberta, e que colou lá o endereço deste. Para tentar de novo, cancele nos dois, espere um minuto, copie outra vez os endereços (mudam de vez em quando) e comece pelo que corre em Docker"
	symmetric   = "a rede deste computador usa outra porta para cada destino (NAT simétrico, comum em dados móveis): o outro lado só o consegue encontrar se a rede dele aceitar qualquer porta. Se não resultar, use outra rede ou um gateway https://"
	sameNetwork = "os dois saem pelo mesmo endereço público: se estiverem na mesma rede, use antes o IP local e a porta, por exemplo 192.168.1.20:8531"
)

// View e o que o painel mostra de um encontro.
type View struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	// Own e o endereco deste computador, que o outro lado tambem deve colar.
	Own       string `json:"own,omitempty"`
	State     string `json:"state"`
	Message   string `json:"message,omitempty"`
	PeerName  string `json:"peerName,omitempty"`
	PairingID string `json:"pairingId,omitempty"`
}

type meeting struct {
	View
	at     netip.AddrPort
	terms  model.Terms
	cancel context.CancelFunc
	ended  time.Time
}

// end acaba a procura; com s.mu.
func (m *meeting) end(state, message string) {
	m.State, m.Message, m.ended = state, message, time.Now()
	m.cancel()
}
