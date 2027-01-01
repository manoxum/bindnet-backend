package permissions

import (
	"errors"
	"slices"
)

// Choices e o que se escolheu para um no, pela chave.
type Choices map[string]string

func (i Item) accepts(value string) bool {
	if i.Kind == "choice" {
		return slices.ContainsFunc(i.Options, func(o Option) bool { return o.Value == value })
	}
	return value == On || value == Off
}

// Tree e a arvore de um no, com o que esta escolhido em cada item.
func Tree(mobile bool, chosen Choices) []Item { return tree(catalog, mobile, chosen) }

func tree(items []Item, mobile bool, chosen Choices) []Item {
	found := []Item{}
	for _, item := range items {
		if item.only == computer && mobile || item.only == phone && !mobile {
			continue
		}
		if value, set := chosen[item.Key]; set && item.accepts(value) {
			item.Value = value
		}
		if item.Items != nil {
			item.Items = tree(item.Items, mobile, chosen)
		}
		found = append(found, item)
	}
	return found
}

// Level e o que vale mesmo: Off se algum grupo acima estiver desligado, ou se o item nao for deste no.
func Level(mobile bool, chosen Choices, key string) string {
	return level(Tree(mobile, chosen), key)
}

func level(items []Item, key string) string {
	for _, item := range items {
		if item.Key == key {
			return item.Value
		}
		if item.Value != Off {
			if found := level(item.Items, key); found != Off {
				return found
			}
		}
	}
	return Off
}

// Apply junta mudancas ao que estava escolhido; uma chave ou um valor desconhecidos recusam todas.
func Apply(mobile bool, chosen, changes Choices) (Choices, error) {
	known := map[string]Item{}
	var walk func([]Item)
	walk = func(items []Item) {
		for _, item := range items {
			known[item.Key] = item
			walk(item.Items)
		}
	}
	walk(Tree(mobile, nil))
	next := Choices{}
	for key, value := range chosen {
		next[key] = value
	}
	for key, value := range changes {
		item, found := known[key]
		if !found || !item.accepts(value) {
			return nil, errors.New("permissão desconhecida: " + key)
		}
		if next[key] = value; value == item.Value {
			delete(next, key)
		}
	}
	return next, nil
}
