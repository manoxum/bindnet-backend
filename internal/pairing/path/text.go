package path

import (
	"fmt"
	"log"
	"strings"
)

// kinds e results sao as palavras de cada caminho e resultado. O painel e as janelas mostram
// estas; o app Android tem as suas (core/pairing/way/PairingWay.kt).
var kinds = map[string]string{
	LAN: "rede local", VPN: "rede privada (VPN)", Internet: "endereço público", Gateway: "gateway",
	Opened: "ligação aberta pelo outro", Public: "procura na rede pública", P2P: "internet direta", Mesh: "malha, através de outro Bindnet",
}

var results = map[string]string{
	Used: "usado", Found: "encontrou-o", Absent: "não o encontrou", Silent: "sem resposta",
	OtherPort: "respondeu por outra porta e não ligou", OneWay: "só passou num sentido",
	SameNetwork: "não ligou: os dois saem pelo mesmo endereço público", Refused: "recusado",
	Unreachable: "não ligou", Trying: "a tentar", Pending: "ainda sem resposta quando o pedido seguiu",
}

// View e o resumo com o texto pronto a mostrar.
type View struct {
	Way
	// Text: o caminho usado e o tempo; "" enquanto nao ha.
	Text string `json:"text,omitempty"`
	// Others: uma linha por cada alternativa.
	Others []string `json:"others,omitempty"`
}

// View da nil se nao houver nada para mostrar.
func (w *Way) View() *View {
	if w == nil || w.Used == "" && len(w.Tries) == 0 {
		return nil
	}
	view := &View{Way: *w}
	if w.Used != "" {
		view.Text = first(kinds[w.Used])
		if w.MS > 0 {
			view.Text += ", em " + span(w.MS)
		}
	}
	for _, one := range w.Tries {
		if one.Result != Used {
			view.Others = append(view.Others, fmt.Sprintf("%s: %s (%s)", first(kinds[one.Kind]), results[one.Result], span(one.MS)))
		}
	}
	return view
}

// Record escreve o resumo no diario: event diz o que aconteceu ao pedido.
func (w *Way) Record(event string) {
	view := w.View()
	if view == nil {
		return
	}
	text := view.Text
	if text == "" {
		text = "nenhum caminho serviu"
	}
	if len(view.Others) > 0 {
		text += "; alternativas: " + strings.Join(view.Others, "; ")
	}
	log.Printf("[backend] emparelhamento: %s: %s", event, text)
}

func first(text string) string {
	if text == "" {
		return ""
	}
	letters := []rune(text)
	return strings.ToUpper(string(letters[0])) + string(letters[1:])
}

// span: "0,4 s", "26 s", "2 min 5 s".
func span(ms int64) string {
	switch {
	case ms < 10_000:
		return strings.Replace(fmt.Sprintf("%.1f s", float64(ms)/1000), ".", ",", 1)
	case ms < 60_000:
		return fmt.Sprintf("%d s", (ms+500)/1000)
	}
	return fmt.Sprintf("%d min %d s", ms/60_000, ms/1000%60)
}
