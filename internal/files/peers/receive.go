package peers

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/peers/channel"
	"bindnet/backend/internal/files/peers/mailbox"
	"bindnet/backend/internal/files/reply"
	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/permissions"
)

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

// receive guarda um ficheiro enviado por um par como pendente: so passa para a
// lista de ficheiros quando o operador o aceita.
func (p *Peers) receive(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	pr, ok := p.PeerAuth(w, r)
	if !ok {
		return
	}
	name, to := naming.CleanName(r.URL.Query().Get("name")), r.URL.Query().Get("to")
	size, _ := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	if name == "" || size <= 0 || size > storage.MaxFileSize || r.ContentLength != size {
		http.Error(w, "ficheiro inválido (nome, tamanho conhecido e até 128 MB)", http.StatusBadRequest)
		return
	}
	proof := r.URL.Query().Get(channel.ClipQuery)
	// Prova quem e antes de ocupar disco. Uma versao que nao diga o SHA-256 so se
	// podia conferir no fim, depois de guardar ate 128 MB de quem quisesse.
	announced, err := channel.Announced(pr, r, name, size, to, started)
	if err == nil && announced == "" {
		http.Error(w, "o envio não traz o SHA-256 do conteúdo: atualize o Bindnet que envia", http.StatusUpgradeRequired)
		return
	}
	if err != nil || (proof != "" && !channel.ClipProven(pr, channel.Canonical(name, size, announced, to), proof)) {
		http.Error(w, "assinatura inválida", http.StatusUnauthorized)
		return
	}
	kind := permissions.FilesReceive
	if proof != "" {
		kind = permissions.FilesClipboard
	}
	if !permissions.Allowed(r.Context(), p.Store.DB, pr.ID, pr.Mobile, kind) {
		http.Error(w, "este nó não aceita isto de si: o dono desligou-o nas permissões", http.StatusForbidden)
		return
	}
	if _, loaded := p.busy.LoadOrStore(pr.ID, true); loaded {
		http.Error(w, "já há um envio seu em curso", http.StatusTooManyRequests)
		return
	}
	defer p.busy.Delete(pr.ID)
	count, total, err := mailbox.PendingUsage(r.Context(), p.Store.DB, pr.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if count >= mailbox.MaxInboxPerPairing || total+size > mailbox.MaxInboxBytes {
		http.Error(w, "há ficheiros pendentes demais neste Bindnet: o operador tem de aceitar ou descartar", http.StatusInsufficientStorage)
		return
	}
	key := "peers/" + time.Now().UTC().Format("2006/01/02/") + naming.NewToken()
	hasher := sha256.New()
	counted := &countReader{r: io.LimitReader(io.TeeReader(r.Body, hasher), size+1)}
	if err := p.Store.Blobs.Put(storage.Bucket, key, counted); err != nil {
		_ = p.Store.Blobs.Delete(storage.Bucket, key)
		http.Error(w, "envio interrompido", http.StatusBadRequest)
		return
	}
	if counted.n != size || hex.EncodeToString(hasher.Sum(nil)) != announced {
		_ = p.Store.Blobs.Delete(storage.Bucket, key)
		http.Error(w, "o conteúdo não é o que foi anunciado", http.StatusUnauthorized)
		return
	}
	contentType := naming.ContentTypeOf(name)
	if proof == "" { // com prova e area de transferencia: nunca se guarda
		p.Store.Keep(r.Context(), key, name, size, "in")
	}
	if to != "" {
		p.relay(w, r, pr, to, storage.File{Name: name, SizeBytes: size, ContentType: contentType, ObjectKey: key}, proof != "")
		return
	}
	rec, err := mailbox.InsertReceived(r.Context(), p.Store.DB, mailbox.Received{PairingID: pr.ID, PeerName: pr.PeerName, Name: name, SizeBytes: size, ContentType: contentType, ObjectKey: key, Clipboard: proof != ""})
	if err != nil {
		_ = p.Store.Blobs.Delete(storage.Bucket, key)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("[backend] ficheiros: %q (%d bytes) recebido de %q, a aguardar aceitação", name, size, pr.PeerName)
	if rec.Clipboard {
		p.Store.Emit("📋 "+pr.PeerName, "Enviou algo para a sua área de transferência. Copie-o em Receber.", "/files#receive")
	} else {
		p.Store.Emit("📨 Ficheiro de "+pr.PeerName, name+" ("+naming.HumanSize(size)+") aguarda a sua aceitação.", "/files#receive")
	}
	reply.JSONStatus(w, map[string]string{"id": rec.ID}, nil, http.StatusInternalServerError)
}
