// Package notes sao as frases que o painel mostra de um encontro.
package notes

import (
	"errors"

	"bindnet/backend/internal/pairing/path"
)

var (
	ErrNotP2P   = errors.New("o «Endereço P2P» é um IPv4 público e a porta que o outro Bindnet mostra, por exemplo 203.0.113.7:41822")
	ErrSelf     = errors.New("esse é o endereço P2P deste computador; cole o do outro")
	ErrTooMany  = errors.New("já anda à procura de outros Bindnets; espere ou cancele")
	ErrSilence  = "o outro Bindnet não respondeu em 5 minutos. Confirme que ele está atualizado, com a página do endereço P2P aberta, e que colou lá o endereço deste. Para tentar de novo, cancele nos dois, espere um minuto, copie outra vez os endereços (mudam de vez em quando) e comece pelo que corre em Docker"
	Symmetric   = "a rede deste computador usa outra porta para cada destino (NAT simétrico, comum em dados móveis): o outro lado só o consegue encontrar se a rede dele aceitar qualquer porta. Se não resultar, use outra rede ou um gateway https://"
	ErrNobody   = errors.New("não se ligou a esse ID em 5 minutos. Há redes que não deixam ligar diretamente (sobretudo dados móveis e operadoras que partilham o IP entre clientes): ligue um dos dois a outra rede, ou use um gateway https://.")
	ErrOtherID  = errors.New("quem respondeu não tem o ID escrito; o pedido foi cancelado")
	SameNetwork = "os dois saem pelo mesmo endereço público: se estiverem na mesma rede, use antes o IP local e a porta, por exemplo 192.168.1.20:8531"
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
	// Way: os caminhos tentados ate agora e, no fim, o usado.
	Way *path.View `json:"way,omitempty"`
}

// Nobody e o texto de uma procura pelo ID que acabou sem resposta, com o ultimo passo dela.
func Nobody(step string, symmetric bool) string {
	text := ErrNobody.Error() + " Último passo: " + step + "."
	if symmetric {
		text += " Além disso, " + Symmetric + "."
	}
	return text
}
