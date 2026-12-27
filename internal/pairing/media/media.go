// Package media guarda por que meios cada sessao de um emparelhamento aceita
// ligacoes. E uma escolha de cada no sobre o que entra nele: nao se negoceia.
package media

import (
	"errors"
	"slices"
	"strings"
)

// Meios. O agente e o app usam os mesmos nomes.
const (
	P2P       = "p2p"     // internet direta entre os dois nos; o gateway so os apresenta
	Gateway   = "gateway" // internet, pelo gateway publico
	Network   = "network" // rede local, com ou sem fio
	USB       = "usb"
	Bluetooth = "bluetooth"
)

var all = []string{P2P, Gateway, Network, USB, Bluetooth}

// Rules sao os meios aceites em cada sessao.
type Rules struct {
	Services []string `json:"services"`
	Control  []string `json:"control"`
	Display  []string `json:"display"`
}

// Default: os servicos por todos os meios; o rato, o teclado e o ecra nao
// passam pelo gateway se o dono o nao pedir, mas vao pela internet direta.
func Default() Rules {
	return Rules{Services: slices.Clone(all), Control: without(all, Gateway), Display: without(all, Gateway)}
}

func without(list []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(item string) bool { return item == name })
}

// Clean ordena e confere. Cada sessao precisa de pelo menos um meio: para
// fechar uma sessao encerra-se o acordo dela.
func (r *Rules) Clean() error {
	for _, list := range []*[]string{&r.Services, &r.Control, &r.Display} {
		cleaned, err := clean(*list)
		if err != nil {
			return err
		}
		*list = cleaned
	}
	return nil
}

func clean(list []string) ([]string, error) {
	cleaned := []string{}
	for _, name := range all {
		if slices.Contains(list, name) {
			cleaned = append(cleaned, name)
		}
	}
	for _, name := range list {
		if !slices.Contains(all, name) {
			return nil, errors.New("meio de ligação desconhecido")
		}
	}
	if len(cleaned) == 0 {
		return nil, errors.New("escolha pelo menos um meio para cada sessão")
	}
	return cleaned, nil
}

// Offered e a lista a anunciar a quem usa os servicos: sem a internet direta
// para quem nao a conhece (um Bindnet antigo deitava a lista inteira fora).
func Offered(services []string, knowsP2P bool) []string {
	if knowsP2P {
		return services
	}
	return without(services, P2P)
}

// parse le uma coluna; vazia (ou estragada) vale o valor por defeito.
func parse(value string, fallback []string) []string {
	list, err := clean(strings.FieldsFunc(value, func(r rune) bool { return r == ',' }))
	if err != nil {
		return fallback
	}
	return list
}

// Direct diz se a lista deixa entrar por algum meio sem ser a internet (nem
// pelo gateway nem a direta).
func Direct(list []string) bool {
	return slices.ContainsFunc(list, func(name string) bool { return name != Gateway && name != P2P })
}

// Known fica so com os meios que este Bindnet conhece: um no mais novo pode
// anunciar outros, e isso nao pode apagar a escolha dele.
func Known(list []string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(name string) bool { return !slices.Contains(all, name) })
}
