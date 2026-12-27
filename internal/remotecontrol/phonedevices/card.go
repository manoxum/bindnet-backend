package phonedevices

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// Card e o que o agente precisa para receber um aparelho: uma ligacao so para
// ele, que so existe enquanto a autorizacao valer.
type Card struct {
	Device string `json:"device"`
	ID     string `json:"id"`
	Key    string `json:"key"`
	// Media: por que meios pode chegar.
	Media []string `json:"media"`
	// Stop cresce a cada «Parar» deste computador; Wish e o que se pediu a camara.
	Stop int  `json:"stop"`
	Wish Wish `json:"wish"`
}

// cardKeys deriva o identificador e a chave da ligacao de uma autorizacao. Quem as
// tiver nao assina pedidos do emparelhamento, e morrem com ela.
func cardKeys(shared, grant string) (id, key string) {
	secret, _ := hex.DecodeString(shared)
	derive := func(label string) []byte {
		h := hmac.New(sha256.New, secret)
		h.Write([]byte(label + grant))
		return h.Sum(nil)
	}
	return hex.EncodeToString(derive("bindnet-card-v1:id:")[:16]), hex.EncodeToString(derive("bindnet-card-v1:key:"))
}

// nearby sao os meios que servem a imagem e o som de um celular: os que se aceitam
// para o ecra, menos a internet (nunca sai de perto) e o Bluetooth (nao chega).
func nearby(display []string) []string {
	found := []string{}
	for _, name := range display {
		if name == media.Network || name == media.USB {
			found = append(found, name)
		}
	}
	return found
}

func newCard(p pairing.Pairing, device string, g Grant, display []string, t turns) Card {
	id, key := cardKeys(p.SharedKey, g.ID)
	return Card{Device: device, ID: id, Key: key, Media: nearby(display), Stop: t.stop, Wish: t.wish}
}

// Wish e o que este computador pede a camara do celular. Turn cresce a cada pedido;
// o que fica vazio nao muda. O celular so faz o que souber fazer.
type Wish struct {
	Turn    int    `json:"turn"`
	Quality string `json:"quality,omitempty"`
	Facing  string `json:"facing,omitempty"`
	Torch   *bool  `json:"torch,omitempty"`
}

func (w Wish) valid() error {
	if !slices.Contains([]string{"", "720p", "1080p", "4k"}, w.Quality) || !slices.Contains([]string{"", "back", "front"}, w.Facing) {
		return errors.New("escolha da câmara inválida")
	}
	return nil
}

// with junta um pedido ao anterior.
func (w Wish) with(next Wish) Wish {
	w.Turn++
	if next.Quality != "" {
		w.Quality = next.Quality
	}
	if next.Facing != "" {
		w.Facing = next.Facing
	}
	if next.Torch != nil {
		w.Torch = next.Torch
	}
	return w
}

// turns e o que muda a meio de um uso; nao se guarda, comeca do zero com o servidor.
type turns struct {
	stop int
	wish Wish
}
