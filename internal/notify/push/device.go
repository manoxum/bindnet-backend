package push

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/notify"
)

// test envia logo um aviso ao browser que o pediu, para a pessoa ver se chega.
func (s *Service) test(w http.ResponseWriter, r *http.Request, ref string) {
	rows, err := list(r.Context(), s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	at := slices.IndexFunc(rows, func(item row) bool { return item.sessionRef == ref })
	if at < 0 {
		http.Error(w, errUnknown.Error(), http.StatusConflict)
		return
	}
	msg := message{Kind: notify.KindSystem, Title: "Aviso de teste do Bindnet", Link: "/monitor"}
	if err := s.send(r.Context(), rows[at], msg.encode(), time.Minute, true); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// browserLabel da um nome reconhecivel a lista («Chrome em Android»), sem
// guardar o User-Agent. A ordem conta: o Edge tambem diz Chrome e Safari.
func browserLabel(agent string) string {
	pick := func(fallback string, pairs ...[2]string) string {
		for _, pair := range pairs {
			if strings.Contains(agent, pair[0]) {
				return pair[1]
			}
		}
		return fallback
	}
	browser := pick("Navegador", [2]string{"Edg", "Edge"}, [2]string{"OPR/", "Opera"}, [2]string{"SamsungBrowser", "Samsung Internet"},
		[2]string{"Firefox", "Firefox"}, [2]string{"Chrome", "Chrome"}, [2]string{"Safari", "Safari"})
	system := pick("", [2]string{"Android", " em Android"}, [2]string{"iPhone", " em iPhone"}, [2]string{"iPad", " em iPad"},
		[2]string{"Windows", " em Windows"}, [2]string{"Mac OS", " em Mac"}, [2]string{"Linux", " em Linux"})
	return browser + system
}
