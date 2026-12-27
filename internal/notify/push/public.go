package push

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode"

	"bindnet/backend/internal/notify"
)

// message e o que passa pelo servico de push. Vai cifrado, mas mesmo assim so
// leva um titulo escolhido aqui: nunca o do sino, que tem nomes de ficheiros,
// aparelhos e pessoas.
type message struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Link  string `json:"link"`
}

// known liga os titulos do sino aos de push pela parte fixa do texto.
type known struct {
	kind, prefix, suffix, title string
	ttl                         time.Duration
}

const (
	usefulFor = 12 * time.Hour
	// askFor: um pedido que espera resposta expira em 60 s; depois ja nao serve.
	askFor = time.Minute
)

var titles = []known{
	{"pairing", "Pedido de emparelhamento", "", "Pedido de emparelhamento", usefulFor},
	{"pairing", "Emparelhamento ativo", "", "Emparelhamento ativo", usefulFor},
	{"pairing", "Emparelhamento terminado", "", "Emparelhamento terminado", usefulFor},
	{"pairing", "Pedido de acesso SSH", "", "Pedido de acesso SSH à espera de resposta", askFor},
	{"pairing", "SSH de nó de confiança", "", "Sessão SSH aberta por um nó de confiança", usefulFor},
	{"pairing", "", " sem resposta", "Um Bindnet deixou de responder", usefulFor},
	{"pairing", "", " voltou", "Um Bindnet voltou a responder", usefulFor},
	{"pairing", "", " partilhou serviços", "Um Bindnet partilhou serviços", usefulFor},
	{"pairing", "", " retirou serviços", "Um Bindnet retirou serviços", usefulFor},
	{"files", "Ficheiro recebido", "", "Ficheiro recebido", usefulFor},
	{"files", "Ficheiro de ", "", "Ficheiro à espera da sua aceitação", usefulFor},
	{"files", "", " descarregado", "Ficheiro descarregado", usefulFor},
	{"files", "", " descarregada", "Pasta descarregada", usefulFor},
	{"system", "Cópia de segurança com falhas", "", "Cópia de segurança com falhas", usefulFor},
	{"system", "Guarde a frase-passe das cópias", "", "Guarde a frase-passe das cópias de segurança", usefulFor},
	{"system", "Cópias do Bindnet em falta", "", "Cópias de segurança em falta", usefulFor},
	{"system", "Consumo alto: ", "", "Consumo alto de um dispositivo", usefulFor},
	{"system", "", " em baixo", "Um serviço vigiado está em baixo", usefulFor},
	{"system", "", " voltou", "Um serviço vigiado voltou", usefulFor},
}

// kinds sao as categorias do sino, com o titulo de um evento que ainda nao
// esta na lista acima.
var kinds = map[string]string{
	notify.KindMesh:    "Novidade na malha",
	notify.KindPairing: "Novidade num emparelhamento",
	notify.KindFiles:   "Novidade nos ficheiros",
	notify.KindSystem:  "Novo alerta do Bindnet",
}

func describe(item notify.Item) (message, time.Duration) {
	out := message{ID: item.ID, Kind: item.Kind, Title: kinds[item.Kind], Link: panelPath(item.Link)}
	// Os titulos do sino comecam por um emoji.
	text := strings.TrimLeftFunc(item.Title, func(r rune) bool { return !unicode.IsLetter(r) && r != '«' })
	for _, k := range titles {
		if k.kind == item.Kind && strings.HasPrefix(text, k.prefix) && strings.HasSuffix(text, k.suffix) {
			out.Title = k.title
			return out, k.ttl
		}
	}
	if out.Title == "" {
		out.Title = kinds[notify.KindSystem]
	}
	return out, usefulFor
}

func (m message) encode() []byte {
	data, _ := json.Marshal(m)
	return data
}

// panelPath deixa so a pagina do painel: nada de outros sites nem de
// parametros, que podiam levar um codigo.
func panelPath(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host != "" || u.Scheme != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(link, "\\") || len(link) > 200 {
		return "/"
	}
	return (&url.URL{Path: u.Path, Fragment: u.Fragment}).String()
}
