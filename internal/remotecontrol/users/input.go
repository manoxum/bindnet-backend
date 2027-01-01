package users

import (
	"errors"
	"maps"
	"strings"
	"unicode/utf8"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/users/agreement"
	"bindnet/backend/internal/strength"
)

// ErrGone: o utilizador foi apagado entretanto.
var ErrGone = errors.New("este utilizador já não existe")

// ErrNotTrusted: um no so pode dar entrada depois de os dois lados terem aceite o emparelhamento.
var ErrNotTrusted = errors.New("só pode definir a senha depois de o emparelhamento ser aceite pelos dois lados")

// Input cria ou altera um utilizador, sempre por inteiro; so os segredos vazios mantem os atuais.
type Input struct {
	Name         string            `json:"name"`
	Enabled      bool              `json:"enabled"`
	Password     string            `json:"password"`
	PIN          string            `json:"pin"`
	DropPassword bool              `json:"dropPassword"`
	DropPIN      bool              `json:"dropPin"`
	AnyNode      bool              `json:"anyNode"`
	Nodes        []string          `json:"nodes"`
	Agreement    string            `json:"agreement"`
	Own          agreement.Choices `json:"own"`

	// Uma senha de antes: o acordo fica o dessa altura, so com ou sem o ecra.
	Before, Screen bool `json:"-"`
}

func (in *Input) check() error {
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 60:
		return errors.New("dê um nome ao utilizador (até 60 caracteres)")
	case in.Password != "" && strength.Password(in.Password) != nil:
		return strength.Password(in.Password)
	case in.PIN != "" && strength.PIN(in.PIN) != nil:
		return strength.PIN(in.PIN)
	case !in.Before && in.Agreement != FollowsStandard && in.Agreement != OwnAgreement:
		return errors.New("escolha o acordo padrão ou um acordo específico")
	}
	return in.Own.Validate()
}

// allowed confere os nos pedidos; live diz os que existem e se o emparelhamento ja vale. Um que o utilizador ja tinha
// fica, mesmo a espera: mudar-lhe o nome nao depende disso.
func (in *Input) allowed(before User, live map[string]bool) error {
	if in.AnyNode {
		in.Nodes = nil
		return nil
	}
	kept, seen := []string{}, map[string]bool{}
	for _, node := range in.Nodes {
		trusted, known := live[node]
		switch {
		case !known:
			return pairing.ErrNotFound
		case !trusted && !contains(before.Nodes, node):
			return ErrNotTrusted
		case !seen[node]:
			kept, seen[node] = append(kept, node), true
		}
	}
	in.Nodes = kept
	return nil
}

func contains(all []string, one string) bool {
	for _, each := range all {
		if each == one {
			return true
		}
	}
	return false
}

// Input e o utilizador como esta, para quem so quer mudar uma parte.
func (u User) Input() Input {
	own := agreement.Choices{}
	maps.Copy(own, u.Own)
	return Input{Name: u.Name, Enabled: u.Enabled, AnyNode: u.AnyNode, Nodes: u.Nodes, Agreement: u.Agreement, Own: own, Before: u.stored == fromBefore, Screen: u.screen}
}
