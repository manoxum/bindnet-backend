// Package agreement diz o que um utilizador remoto pode fazer: o catalogo, o acordo padrao deste computador e as
// diferencas de quem tem um acordo seu.
package agreement

import (
	"errors"
	"maps"

	"bindnet/backend/internal/permissions"
)

// O que um acordo da. So entra aqui o que este computador faz cumprir.
const (
	Pointer = "control.pointer"
	Screen  = "control.screen"
	Display = "control.display"
)

// Choices sao valores do catalogo: os do acordo padrao, ou as diferencas de um utilizador.
type Choices map[string]string

// catalog: Value e o do acordo padrao enquanto ninguem o mudar.
var catalog = []permissions.Item{
	{Key: "control", Title: "Controle e ecrã", Kind: "group", Value: permissions.On, Items: []permissions.Item{
		{Key: Pointer, Title: "Mexer no rato e no teclado", Kind: "switch", Value: permissions.On},
		{Key: Screen, Title: "Ver o ecrã e ouvir o som", Kind: "switch", Value: permissions.On},
		{Key: Display, Title: "Usar este ecrã como monitor", Kind: "switch", Value: permissions.Off},
	}},
}

// Rights e o acordo de um utilizador, ja resolvido.
type Rights struct {
	Pointer, Screen, Display bool
}

func defaults() Choices {
	all := Choices{}
	for _, group := range catalog {
		for _, item := range group.Items {
			all[item.Key] = item.Value
		}
	}
	return all
}

// Validate recusa o que nao esta no catalogo.
func (c Choices) Validate() error {
	known := defaults()
	for key, value := range c {
		if _, found := known[key]; !found || value != permissions.On && value != permissions.Off {
			return errors.New("o acordo tem um valor desconhecido: " + key)
		}
	}
	return nil
}

// Over poe as diferencas por cima do padrao.
func (c Choices) Over(standard Choices) Choices {
	all := maps.Clone(standard)
	maps.Copy(all, c)
	return all
}

// Beyond fica so com o que foge ao padrao.
func (c Choices) Beyond(standard Choices) Choices {
	left := maps.Clone(c)
	maps.DeleteFunc(left, func(key, value string) bool { return standard[key] == value })
	return left
}

// Rights resolve um acordo completo.
func (c Choices) Rights() Rights {
	return Rights{Pointer: c[Pointer] == permissions.On, Screen: c[Screen] == permissions.On, Display: c[Display] == permissions.On}
}

// Legacy e o que uma senha de antes dava: o rato e o teclado, este ecra como monitor e, se o dizia, ver o ecra.
func Legacy(screen bool) Choices {
	return Choices{Pointer: permissions.On, Display: permissions.On, Screen: onOff(screen)}
}

func onOff(on bool) string {
	if on {
		return permissions.On
	}
	return permissions.Off
}
