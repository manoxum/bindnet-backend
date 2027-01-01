package relay

import (
	"archive/zip"
	"log"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"

	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/relay/hub"
	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/platform/requestip"
)

// maxPicked chega para escolher um a um todos os ficheiros de uma partilha.
const maxPicked = 8 << 20

// servePicked leva num .zip so os ficheiros (p) e as pastas (d) escolhidos na pagina.
func servePicked(w http.ResponseWriter, r *http.Request, svc *Service, share hub.Share, found bool) {
	if !found || share.Kind != "folder" {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPicked)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "escolha invalida", http.StatusBadRequest)
		return
	}
	files, folders := map[string]bool{}, r.PostForm["d"]
	for _, p := range r.PostForm["p"] {
		files[p] = true
	}
	if len(folders) > 1000 {
		http.Error(w, "escolha invalida", http.StatusBadRequest)
		return
	}
	picked := share
	picked.Entries, picked.SizeBytes = nil, 0
	for _, e := range share.Entries {
		if files[e.Path] || slices.ContainsFunc(folders, func(d string) bool { return d != "" && strings.HasPrefix(e.Path, d+"/") }) {
			picked.Entries = append(picked.Entries, e)
			picked.SizeBytes += e.Size
		}
	}
	if picked.Items = len(picked.Entries); picked.Items == 0 {
		http.Error(w, "nada do que escolheu esta na pasta; atualize a pagina", http.StatusNotFound)
		return
	}
	name := share.Name
	if len(folders) == 1 && len(files) == 0 {
		name = path.Base(folders[0])
	}
	serveRelayZip(w, r, svc, picked, name)
}

func serveRelayZip(w http.ResponseWriter, r *http.Request, svc *Service, share hub.Share, name string) {
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": naming.Visible(naming.CleanName(name)) + ".zip"}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Accel-Buffering", "no")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	if !svc.relay.Online(share.ID) {
		relayFailure(w, hub.ErrOffline)
		return
	}
	remote := requestip.ClientIP(r)
	w.WriteHeader(http.StatusOK)
	zw := zip.NewWriter(w)
	var written int64
	var failure error
	for _, e := range share.Entries {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: naming.Shown(e.Path), Method: zip.Store, Modified: share.CreatedAt})
		if err != nil {
			failure = err
			break
		}
		if e.Size == 0 {
			continue
		}
		t, err := svc.relay.Pull(share.ID, e, 0, e.Size)
		if err != nil {
			failure = err
			break
		}
		n, err := svc.relay.Stream(r.Context(), t, fw, nil)
		svc.relay.Finish(t)
		written += n
		if err != nil {
			failure = err
			break
		}
	}
	state := "completed"
	if failure != nil {
		// Zip truncado: nao fechar o diretorio central para o cliente perceber a falha.
		state = "failed"
		log.Printf("[backend] ficheiros: relay da pasta %q falhou: %v", share.Name, failure)
	} else {
		failure = zw.Close()
		if failure != nil {
			state = "failed"
		} else {
			svc.relay.CountDownload(share.ID)
			svc.Emit("📤 Pasta «"+share.Name+"» descarregada", "Por "+remote+" ("+naming.HumanSize(written)+").", "/files#send")
		}
	}
	svc.LogHistory(storage.HistoryRow{Direction: "sent", Kind: "folder", Name: share.Name, Size: share.SizeBytes, Items: share.Items, Remote: remote, Bytes: written, Status: state})
}
