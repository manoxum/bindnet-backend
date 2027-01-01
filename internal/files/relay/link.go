package relay

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/pages"
	"bindnet/backend/internal/files/relay/hub"
	"bindnet/backend/internal/files/relay/viewer"
)

// relayLink serve o link publico: pagina no browser, ficheiro (ou zip de uma
// pasta) para curl/wget e para `?download=1`.
func relayLink(svc *Service, public bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		share, found := hub.Share{}, false
		if naming.TokenPattern.MatchString(token) {
			share, found = svc.relay.ByToken(token)
			if public && !share.PublicLink {
				found = false
			}
		}
		if found && !svc.Links.Enter(w, r, token) {
			return
		}
		if r.Method == http.MethodPost {
			servePicked(w, r, svc, share, found)
			return
		}
		// Alguem esta a ver: pedir a aba dona que volte a percorrer a pasta.
		if found {
			svc.relay.Watch(share.ID)
		}
		// ?status=1: estado do dispositivo que partilha (a pagina consulta-o para
		// mostrar «offline» e retomar sozinha quando ele voltar).
		if r.URL.Query().Get("status") != "" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = fmt.Fprintf(w, `{"found":%t,"online":%t,"rev":%d,"locked":false}`, found, found && svc.relay.Online(share.ID), share.Rev)
			return
		}
		// ?list=1: a lista atual, para a pagina se atualizar sem recarregar.
		if found && r.URL.Query().Get("list") != "" {
			viewer.ServeList(w, &share)
			return
		}
		if pages.WantsHTML(r) {
			if !found {
				viewer.ServePage(w, nil)
				return
			}
			viewer.ServePage(w, &share)
			return
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		switch {
		case share.Kind == "folder" && (q.Get("p") != "" || q.Get("f") != ""):
			idx, ok := entryIndex(share.Entries, q.Get("p"), q.Get("f"))
			if !ok {
				http.NotFound(w, r)
				return
			}
			serveRelayEntry(w, r, svc, share, idx, share.Entries[idx].Path)
		case share.Kind == "folder":
			serveRelayZip(w, r, svc, share, share.Name)
		default:
			serveRelayEntry(w, r, svc, share, 0, share.Name)
		}
	}
}

// entryIndex encontra o ficheiro pelo caminho (p), que nao muda quando a lista
// muda, ou pela posicao (f) dos links antigos.
func entryIndex(entries []hub.Entry, path, position string) (int, bool) {
	if path != "" {
		idx := slices.IndexFunc(entries, func(e hub.Entry) bool { return e.Path == path })
		return idx, idx >= 0
	}
	idx, err := strconv.Atoi(position)
	return idx, err == nil && idx >= 0 && idx < len(entries)
}

func relayFailure(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	switch {
	case errors.Is(err, hub.ErrOffline):
		status = http.StatusServiceUnavailable
	case errors.Is(err, hub.ErrTimeout):
		status = http.StatusGatewayTimeout
	case errors.Is(err, context.Canceled):
		return
	}
	http.Error(w, err.Error(), status)
}
