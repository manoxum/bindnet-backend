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
	Gateway   = "gateway" // internet, pelo gateway publico
	Network   = "network" // rede local, com ou sem fio
	USB       = "usb"
	Bluetooth = "bluetooth"
)

var all = []string{Gateway, Network, USB, Bluetooth}

// Rules sao os meios aceites em cada sessao.
type Rules struct {
	Services []string `json:"services"`
	Control  []string `json:"control"`
	Display  []string `json:"display"`
}

// Default: os servicos por todos os meios; o rato, o teclado e o ecra so
// passam pela internet se o dono o pedir.
func Default() Rules {
	return Rules{Services: slices.Clone(all), Control: slices.Clone(all[1:]), Display: slices.Clone(all[1:])}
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

// parse le uma coluna; vazia (ou estragada) vale o valor por defeito.
func parse(value string, fallback []string) []string {
	list, err := clean(strings.FieldsFunc(value, func(r rune) bool { return r == ',' }))
	if err != nil {
		return fallback
	}
	return list
}

// Direct diz se a lista deixa entrar por algum meio sem ser a internet.
func Direct(list []string) bool {
	return slices.ContainsFunc(list, func(name string) bool { return name != Gateway })
}
