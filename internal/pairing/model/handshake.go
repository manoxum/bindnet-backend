package model

import (
	"encoding/json"
	"errors"
	"time"

	"bindnet/backend/internal/pairing/path"
)

// ConfirmWait e quanto as duas pessoas tem para comparar o codigo.
const ConfirmWait = 10 * time.Minute

// Como se conferiu com quem se emparelhou.
const (
	VerifiedByCode   = "code"
	VerifiedByInvite = "invite"
)

// ErrOldPeer: o outro lado nao sabe emparelhar com codigo confirmado. Nunca se
// desce ao modo antigo, que um intermediario conseguia enganar.
var ErrOldPeer = errors.New("o outro lado tem uma versão antiga do Bindnet, sem o emparelhamento confirmado por código; atualize-o e volte a pedir")

// Handshake e o que se combina num emparelhamento (ver signing.Commitment). So Way sai
// pela API; o segredo e os numeros apagam-se ao
// ativar.
type Handshake struct {
	Commitment string `json:"commitment,omitempty"` // de quem pediu
	Nonce      string `json:"nonce,omitempty"`      // deste no
	Invite     string `json:"invite,omitempty"`     // segredo do QR, ate se responder
	Code       string `json:"code,omitempty"`
	Method     string `json:"method,omitempty"`
	// Here e There: a pessoa deste lado, e a do outro, ja confirmou.
	Here  bool       `json:"here,omitempty"`
	There bool       `json:"there,omitempty"`
	Until *time.Time `json:"until,omitempty"`
	// Way: por que caminho se encontraram e o que mais se tentou. Fica depois de ativo.
	Way *path.Way `json:"way,omitempty"`
}

// Text e a forma guardada na base; vazia quando nao ha nada.
func (h Handshake) Text() string {
	if h == (Handshake{}) {
		return ""
	}
	raw, _ := json.Marshal(h)
	return string(raw)
}

// ReadHandshake le a forma guardada.
func ReadHandshake(text string) (h Handshake, err error) {
	if text != "" {
		err = json.Unmarshal([]byte(text), &h)
	}
	return h, err
}

// OwnRole e o papel com que este no assina; PeerRole, o que o outro tem de usar.
func (p Pairing) OwnRole() string {
	if p.Role == RoleIssuer {
		return RoleIssuer
	}
	return RoleReceiver
}

func (p Pairing) PeerRole() string {
	if p.Role == RoleIssuer {
		return RoleReceiver
	}
	return RoleIssuer
}

// Confirming passa a esperar que as duas pessoas confirmem o codigo.
func (p *Pairing) Confirming(now time.Time) {
	until := now.Add(ConfirmWait)
	p.State, p.SignatureVersion = StateConfirming, 2
	p.Handshake.Method, p.Handshake.Until = VerifiedByCode, &until
}

// Activate liga o emparelhamento ja conferido. A chave privada so servia para
// chegar a partilhada: apaga-se, e com ela o que ficou do acordo.
func (p *Pairing) Activate() {
	p.State, p.SignatureVersion, p.PrivateKey = StateActive, 2, ""
	p.Handshake = Handshake{Code: p.Handshake.Code, Method: p.Handshake.Method, Way: p.Handshake.Way}
}

// ConfirmExpired diz se passou o prazo sem as duas confirmacoes.
func (p Pairing) ConfirmExpired(now time.Time) bool {
	return p.State == StateConfirming && (p.Handshake.Until == nil || !now.Before(*p.Handshake.Until))
}
