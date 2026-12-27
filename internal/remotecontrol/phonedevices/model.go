// Package phonedevices guarda quem pode usar neste computador a camara e o
// microfone de um celular emparelhado. Cada um tem a sua autorizacao, dada sempre
// no celular e com chave e prazo proprios: o controle, o ecra e o som nao os
// incluem. A imagem e o som vao do app ao agente; aqui so passa o acordo
// (docs/SoT/remote-control.md).
package phonedevices

import (
	"errors"
	"regexp"
	"time"
)

// Os dois aparelhos de um celular.
const (
	Camera     = "camera"
	Microphone = "microphone"
)

var devices = []string{Camera, Microphone}

// Estados de uma autorizacao.
const (
	StateNone   = "none"
	StateActive = "active"
	StateDenied = "denied"
	StateEnded  = "ended"
)

const (
	// onceMinutes: so desta vez; acaba quando a pessoa parar.
	onceMinutes = -1
	maxMinutes  = 366 * 24 * 60
	// askedFor: um pedido por responder ha mais do que isto ja nao aparece no celular.
	askedFor = 5 * time.Minute
	// unusedFor: uma autorizacao de uma so vez que nunca comecou nao fica a espera.
	unusedFor = 5 * time.Minute
)

var (
	grantPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

	errDevice  = errors.New("aparelho do celular desconhecido")
	errMinutes = errors.New("prazo inválido")
	errGrant   = errors.New("esta autorização já não vale")
)

// Grant e a autorizacao de um aparelho.
type Grant struct {
	ID      string `json:"-"`
	State   string `json:"state"`
	Minutes int    `json:"minutes"`
	// GrantedAt e quando o celular autorizou; StartedAt, quando comecou o uso que
	// gasta uma autorizacao de uma so vez.
	GrantedAt *time.Time `json:"grantedAt,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	StartedAt *time.Time `json:"startedAt,omitempty"`
	AskedAt   *time.Time `json:"-"`
	// Asked: este computador pediu e o celular ainda nao respondeu.
	Asked        bool `json:"asked"`
	AskedMinutes int  `json:"askedMinutes"`
}

func validMinutes(minutes int) error {
	if minutes < onceMinutes || minutes > maxMinutes {
		return errMinutes
	}
	return nil
}

func known(device string) bool { return device == Camera || device == Microphone }

// allow comeca uma autorizacao nova; a chave da anterior deixa de servir.
func (g *Grant) allow(id string, minutes int, now time.Time) {
	*g = Grant{ID: id, State: StateActive, Minutes: minutes, GrantedAt: &now}
	if minutes > 0 {
		until := now.Add(time.Duration(minutes) * time.Minute)
		g.ExpiresAt = &until
	}
}

func (g *Grant) end() {
	g.State, g.AskedAt = StateEnded, nil
}

// until e o fim do prazo em segundos; 0 = sem prazo.
func (g Grant) until() int64 {
	if g.ExpiresAt == nil {
		return 0
	}
	return g.ExpiresAt.Unix()
}

// at e a autorizacao como vale agora: um prazo passado e um pedido velho ja nao contam.
func (g Grant) at(now time.Time) Grant {
	if g.State == "" {
		g.State = StateNone
	}
	if g.State == StateActive && g.ExpiresAt != nil && !now.Before(*g.ExpiresAt) {
		g.State = StateEnded
	}
	if g.Asked = g.AskedAt != nil && now.Sub(*g.AskedAt) < askedFor; !g.Asked {
		g.AskedMinutes = 0
	}
	return g
}
