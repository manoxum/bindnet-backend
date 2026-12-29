package punch

import (
	"crypto/hmac"
	"crypto/sha256"
	"net/netip"
)

// Um telefone ja emparelhado nao se consegue procurar (muda de rede), e so ele bate: a
// batida vai assinada com a chave do emparelhamento. A quem nao a sabe nao se responde.

// PhoneTag assina uma batida de telefone: mine leva a hora (8 octetos) e um numero ao acaso.
func PhoneTag(key []byte, mine [nonceSize]byte) (tag [nonceSize]byte) {
	mac := hmac.New(sha256.New, key)
	mac.Write(append(append([]byte(magic), signed), mine[:]...))
	copy(tag[:], mac.Sum(nil))
	return tag
}

// Poke abre o NAT deste lado para to sem passar a esperar nada de la: o que de la vier
// continua a ter de se provar.
func (s *Socket) Poke(to netip.AddrPort) { s.send(knock{kind: ask, mine: newNonce()}.bytes(), to) }

// signedKnock atende a batida de um telefone emparelhado; a resposta e a de sempre.
func (s *Socket) signedKnock(from netip.AddrPort, k knock) {
	if s.Phone != nil && s.Phone(from, k.mine, k.echo) {
		s.send(knock{kind: listening, echo: k.mine}.bytes(), from)
	}
}
