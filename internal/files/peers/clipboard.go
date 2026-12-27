package peers

import (
	"context"
	"io"
	"log"
	"net/http"
	"time"

	"bindnet/backend/internal/files/peers/mailbox"
	"bindnet/backend/internal/files/reply"
	"bindnet/backend/internal/files/storage"
)

// clipContent entrega o que espera para ser copiado, sem passar pela lista de
// ficheiros; quem copiou apaga-o a seguir (DELETE /api/files/inbox/{id}).
func (p *Peers) clipContent(w http.ResponseWriter, r *http.Request) {
	rec, err := mailbox.ReceivedByID(r.Context(), p.Store.DB, r.PathValue("id"))
	if err != nil || !rec.Clipboard || rec.State != mailbox.InboxPending {
		http.Error(w, "já não há nada para copiar", http.StatusNotFound)
		return
	}
	blob, err := p.Store.Blobs.Open(storage.Bucket, rec.ObjectKey)
	if err != nil {
		http.Error(w, "já não há nada para copiar", http.StatusNotFound)
		return
	}
	defer blob.Close()
	w.Header().Set("Content-Type", rec.ContentType)
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(w, blob)
}

// clipTaken apaga o que um celular ja copiou ou recusou. E ele que o confirma:
// ter enviado os bytes nao prova que chegaram.
func (p *Peers) clipTaken(w http.ResponseWriter, r *http.Request) {
	pr, ok := p.PeerAuth(w, r)
	if !ok || !p.VerifyEmpty(w, r, pr) {
		return
	}
	file, err := storage.FileByID(r.Context(), p.Store.DB, r.PathValue("fileId"))
	if err != nil || !pr.Mobile || !mailbox.WaitingClip(r.Context(), p.Store.DB, pr.ID, file.ID) {
		http.Error(w, "já não há nada para copiar", http.StatusNotFound)
		return
	}
	reply.JSON(w, map[string]string{"id": file.ID}, p.Store.Delete(r.Context(), file))
}

// RunClipCleanup apaga, de tempos a tempos, o que ninguem copiou dentro do prazo.
func (p *Peers) RunClipCleanup(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := p.dropExpiredClips(ctx); err != nil && ctx.Err() == nil {
			log.Printf("[backend] ficheiros: falha ao limpar a area de transferencia: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (p *Peers) dropExpiredClips(ctx context.Context) error {
	received, queued, err := mailbox.ExpiredClips(ctx, p.Store.DB)
	if err != nil {
		return err
	}
	for id, key := range received {
		if err := p.Store.Blobs.Delete(storage.Bucket, key); err != nil {
			return err
		}
		if _, err := p.Store.DB.ExecContext(ctx, `DELETE FROM peer_files_in WHERE id::text = $1`, id); err != nil {
			return err
		}
	}
	for id, key := range queued {
		if err := p.Store.Delete(ctx, storage.File{ID: id, ObjectKey: key}); err != nil {
			return err
		}
	}
	return nil
}
