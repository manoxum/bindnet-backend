// Package phonenotices mostra ao dono os avisos do celular emparelhado. Só vivem em memória,
// com limite de quantidade e de tempo, e nunca vão para a base de dados nem para registos.
// O texto é de estranhos: entra limitado e sem caracteres de controlo.
package phonenotices

import (
	"regexp"
	"strings"
	"unicode"
)

// Notice é um aviso do celular, como ele o filtrou.
type Notice struct {
	ID       string `json:"id"`
	App      string `json:"app"`
	Title    string `json:"title"`
	Text     string `json:"text"`
	PostedAt int64  `json:"postedAt"`
	Reply    bool   `json:"reply"`
	Dismiss  bool   `json:"dismiss"`
	Hidden   bool   `json:"hidden"`
}

// Result é o que o celular diz de um pedido que lhe foi feito.
type Result struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// Snapshot é tudo o que o celular tem agora; Rev vazio quer dizer desligado.
type Snapshot struct {
	Rev     string   `json:"rev"`
	Notices []Notice `json:"notices"`
	Done    []Result `json:"done"`
}

const (
	maxNotices = 30
	maxTitle   = 120
	maxText    = 600
	maxApp     = 60
	maxReply   = 1000
)

var identifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// clean tira controlos e marcas de direção (que disfarçam texto) e corta em limit letras.
func clean(text string, limit int) string {
	kept := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, text)))
	if len(kept) > limit {
		kept = kept[:limit]
	}
	return string(kept)
}

// accepted deixa passar só o que tem forma de aviso, até ao limite, sem repetidos.
func accepted(notices []Notice) []Notice {
	list, seen := []Notice{}, map[string]bool{}
	for _, n := range notices {
		if len(list) == maxNotices {
			break
		}
		if !identifier.MatchString(n.ID) || seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		n.App, n.Title, n.Text = clean(n.App, maxApp), clean(n.Title, maxTitle), clean(n.Text, maxText)
		// Sem conteúdo não há a que responder.
		n.Reply = n.Reply && !n.Hidden
		list = append(list, n)
	}
	return list
}
