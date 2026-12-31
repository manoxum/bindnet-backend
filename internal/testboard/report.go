package testboard

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// history junta o que veio semeado no catalogo ao registado, do mais antigo ao mais recente.
func history(item Item, results []Result) []Result {
	all := slices.Clone(item.Seed)
	for _, result := range results {
		if result.Item == item.ID {
			all = append(all, result)
		}
	}
	slices.SortStableFunc(all, func(a, b Result) int { return a.At.Compare(b.At) })
	return all
}

// attachmentPath e onde o anexo fica dentro do zip, e o que o Markdown cita.
func attachmentPath(result Result, file Attachment) string {
	return "attachments/" + result.ID + "/" + file.Stored
}

func report(areas []Area, results []Result, now time.Time) string {
	var out, body strings.Builder
	counts := map[string]int{}
	for _, area := range areas {
		fmt.Fprintf(&body, "\n## %s\n", area.Name)
		for _, item := range area.Items {
			past := history(item, results)
			latest := "Por testar"
			if len(past) > 0 {
				latest = outcomes[past[len(past)-1].Result]
			}
			counts[latest]++
			fmt.Fprintf(&body, "\n### %s (`%s`)\n\n- Implementação: %s\n- Último resultado: %s\n- Como testar: %s\n",
				item.Title, item.ID, statuses[item.Status], latest, item.HowTo)
			for _, result := range slices.Backward(past) {
				writeResult(&body, result)
			}
		}
	}
	fmt.Fprintf(&out, "# Estado dos testes do Bindnet\n\nGerado em %s.\n\n", now.Format("2006-01-02 15:04 MST"))
	for _, name := range []string{"Funciona", "Parcial", "Não funciona", "Por testar"} {
		fmt.Fprintf(&out, "- %s: %d\n", name, counts[name])
	}
	out.WriteString(body.String())
	return out.String()
}

func writeResult(out *strings.Builder, result Result) {
	fmt.Fprintf(out, "\n**%s**, %s", outcomes[result.Result], result.At.Format("2006-01-02 15:04 MST"))
	if result.Computer != "" {
		fmt.Fprintf(out, ", em %s", result.Computer)
	}
	out.WriteString("\n")
	// Citado linha a linha: um titulo escrito pela pessoa nao parte a estrutura.
	if result.Description != "" {
		fmt.Fprintf(out, "\n> %s\n", strings.ReplaceAll(strings.ReplaceAll(result.Description, "\r", ""), "\n", "\n> "))
	}
	for _, file := range result.Files {
		fmt.Fprintf(out, "- Anexo: `%s` (%d bytes)\n", attachmentPath(result, file), file.Size)
	}
}
