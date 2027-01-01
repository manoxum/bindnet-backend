// Package permissions guarda o que o acordo com cada no o deixa fazer, item a item, numa arvore. Cada no
// decide sobre o que entra nele e sai dele: nao se negoceia, e um grupo desligado fecha tudo o que tem dentro.
package permissions

// Chaves das folhas que outros pacotes perguntam.
const (
	FilesReceive   = "files.receive"
	FilesClipboard = "files.clipboard"
	FilesShared    = "files.shared"
	FoldersOffer   = "folders.offer"
	DrivesShare    = "drives.share"
	DrivesMount    = "drives.mount"
	ControlRequest = "control.request"
	DisplayRequest = "display.request"
	SystemHotspot  = "system.hotspot"
	SystemFind     = "system.find"
)

// Valores. Os interruptores e os grupos so tem os dois primeiros.
const (
	On    = "on"
	Off   = "off"
	Read  = "read"
	Write = "write"
	Ask   = "ask" // decide-se em cada caso
)

// Option e um dos valores de uma escolha.
type Option struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

// Item e um ramo da arvore. Quem a desenha nao precisa de conhecer as chaves.
type Item struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Detail  string   `json:"detail,omitempty"`
	Kind    string   `json:"kind"` // group | switch | choice
	Options []Option `json:"options,omitempty"`
	Value   string   `json:"value"`
	Items   []Item   `json:"items,omitempty"`

	only  string // computer | phone; vazio: os dois
	table string // guardado numa tabela propria, de antes desta arvore
}

const (
	computer = "computer"
	phone    = "phone"
)

func group(key, title, detail string, items ...Item) Item {
	return Item{Key: key, Title: title, Detail: detail, Kind: "group", Value: On, Items: items}
}

func toggle(key, title, detail string) Item {
	return Item{Key: key, Title: title, Detail: detail, Kind: "switch", Value: On}
}

func (i Item) restricted(who string) Item { i.only = who; return i }

// Value de cada item e o que vale sem ninguem ter escolhido: o que ja se podia fazer antes desta arvore,
// e nada do que e novo e abre alguma coisa.
var catalog = []Item{
	group("files", "Ficheiros", "",
		toggle(FilesReceive, "Receber ficheiros deste nó", "Cada um continua à espera de ser aceite."),
		toggle(FilesClipboard, "Receber na área de transferência", ""),
		toggle(FilesShared, "Ver os ficheiros partilhados aqui", "Os que marcou como visíveis para os outros nós.")),
	group("folders", "Pastas e unidades", "",
		toggle(FoldersOffer, "Oferecer-me pastas", "Vale também para as unidades. As que já aceitou continuam até as encerrar."),
		group("drives", "Pens e discos externos", "",
			Item{Key: DrivesShare, Title: "Partilhar os daqui ao ligá-los", Detail: "Nunca o disco do sistema.", Kind: "choice", Value: Ask,
				Options: []Option{{Ask, "Decidir em cada unidade"}, {Off, "Nunca"}, {Read, "Só ver"}, {Write, "Ver e alterar"}}},
			toggle(DrivesMount, "Montar aqui os dele", "Aparecem quando ele os liga e saem quando os retira.").restricted(computer))),
	group("control", "Controle e ecrã", "O que já está acordado continua até o encerrar.",
		toggle(ControlRequest, "Pedir controle", "Também com senha ou PIN."),
		toggle(DisplayRequest, "Pedir ecrã externo", "Também com senha ou PIN.")),
	group("system", "Este computador", "",
		Item{Key: SystemHotspot, Title: "Gerir o hotspot", Kind: "switch", Value: Off, table: "mesh_mobile_hotspot"},
		Item{Key: SystemFind, Title: "Ligar e desligar «Encontrar pelo ID»", Kind: "switch", Value: Off, table: "mesh_mobile_find_by_id"}).restricted(phone),
}
