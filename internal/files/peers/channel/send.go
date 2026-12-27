package channel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/pairing"
)

const peerTransferTimeout = 30 * time.Minute

// SendToComputer passa duas vezes pelo ficheiro: a primeira calcula o SHA-256
// que a assinatura cobre, a segunda envia-o. phone e um celular desse
// computador; vazio para a caixa dele. clipboard pede que se copie la.
func (p *Channel) SendToComputer(ctx context.Context, pr pairing.Pairing, phone string, f storage.File, clipboard bool) error {
	src, err := p.Store.Blobs.Open(storage.Bucket, f.ObjectKey)
	if err != nil {
		return err
	}
	hasher := sha256.New()
	_, err = io.Copy(hasher, src)
	src.Close()
	if err != nil {
		return err
	}
	digest := hex.EncodeToString(hasher.Sum(nil))
	ctx, cancel := context.WithTimeout(ctx, peerTransferTimeout)
	defer cancel()
	open := func() (io.Reader, int64, error) {
		file, err := p.Store.Blobs.Open(storage.Bucket, f.ObjectKey)
		return file, f.SizeBytes, err
	}
	// O SHA-256 vai a vista para o outro lado conferir a assinatura antes de guardar.
	query := url.Values{"name": {f.Name}, "size": {strconv.FormatInt(f.SizeBytes, 10)}, DigestParam: {digest}}
	if phone != "" {
		query.Set("to", phone)
	}
	signed := Canonical(f.Name, f.SizeBytes, digest, phone)
	if clipboard {
		query.Set(ClipQuery, ClipProof(pr, signed))
	}
	resp, err := p.PeerRequest(ctx, pr, http.MethodPut, "/"+pr.ID+"/files/inbox", query, signed, open)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return refused(resp)
	}
	return nil
}

// ClipQuery marca um envio para a area de transferencia. O valor e uma prova a
// parte da assinatura do envio: um no antigo ignora-a e recebe um ficheiro.
const ClipQuery = "clip"

// ClipProof mostra que foi quem enviou, e nao alguem pelo caminho, a pedir que
// se copie. signed e o que a assinatura do envio ja cobre.
func ClipProof(pr pairing.Pairing, signed []byte) string {
	return pairing.Sign(pr.SharedKey, "CLIPBOARD", "/api/mesh/pairing/"+pr.ID+"/files/inbox", 0, signed)
}

func ClipProven(pr pairing.Pairing, signed []byte, proof string) bool {
	return hmac.Equal([]byte(proof), []byte(ClipProof(pr, signed)))
}
