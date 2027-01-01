package peers

import (
	"log"
	"net/http"

	"bindnet/backend/internal/files/peers/mailbox"
	"bindnet/backend/internal/files/reply"
	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/permissions"
)

// RegisterPeerRoutes regista os pedidos que o outro Bindnet faz a este.
func (p *Peers) RegisterPeerRoutes(mux *http.ServeMux) {
	base := "/api/mesh/pairing/{id}/files/"
	mux.HandleFunc("PUT "+base+"inbox", p.receive)
	p.registerMeshRoutes(mux, base)
	mux.HandleFunc("GET "+base+"shared", func(w http.ResponseWriter, r *http.Request) {
		pr, ok := p.PeerAuth(w, r)
		if !ok || !p.VerifyEmpty(w, r, pr) {
			return
		}
		allowed := permissions.Allowed(r.Context(), p.Store.DB, pr.ID, pr.Mobile, permissions.FilesShared)
		if pr.Mobile { // o que lhe foi enviado continua a ser dele
			list, err := mailbox.ListForPhone(r.Context(), p.Store.DB, pr.ID, allowed)
			answer := map[string]any{"files": list}
			if p.NoticeHint != nil {
				answer["notices"] = p.NoticeHint(pr.ID)
			}
			reply.JSON(w, answer, err)
			return
		}
		if !allowed {
			http.Error(w, "este nó não lhe mostra os ficheiros que partilha", http.StatusForbidden)
			return
		}
		list, err := storage.ListPeerVisible(r.Context(), p.Store.DB)
		reply.JSON(w, map[string]any{"files": list}, err)
	})
	mux.HandleFunc("DELETE "+base+"shared/{fileId}", p.clipTaken)
	mux.HandleFunc("GET "+base+"shared/{fileId}", func(w http.ResponseWriter, r *http.Request) {
		pr, ok := p.PeerAuth(w, r)
		if !ok || !p.VerifyEmpty(w, r, pr) {
			return
		}
		file, err := storage.FileByID(r.Context(), p.Store.DB, r.PathValue("fileId"))
		sent := err == nil && pr.Mobile && mailbox.SentToPhone(r.Context(), p.Store.DB, pr.ID, file.ID)
		visible := err == nil && file.PeerVisible && permissions.Allowed(r.Context(), p.Store.DB, pr.ID, pr.Mobile, permissions.FilesShared)
		if !visible && !sent {
			http.Error(w, "ficheiro não disponível para os pares", http.StatusNotFound)
			return
		}
		if err := p.Store.Serve(r.Context(), w, file); err != nil {
			log.Printf("[backend] ficheiros: falha a servir %s a um par: %v", file.ID, err)
			return
		}
		if sent {
			mailbox.MarkFetched(r.Context(), p.Store.DB, pr.ID, file.ID)
		}
	})
}
