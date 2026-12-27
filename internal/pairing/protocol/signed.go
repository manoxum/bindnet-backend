package protocol

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/signing"
)

// Verified confere a assinatura do pedido com a chave partilhada e recusa a
// copia de um pedido que ja foi aceite (ver signing.Replays).
func Verified(r *http.Request, p model.Pairing, body []byte) bool {
	if p.SharedKey == "" || r.Header.Get(signing.HeaderPairingID) != p.ID {
		return false
	}
	timestamp, signature, now := r.Header.Get(signing.HeaderTimestamp), r.Header.Get(signing.HeaderSignature), time.Now()
	if signing.Verify(p.SharedKey, r.Method, r.URL.Path, timestamp, signature, body, now) != nil {
		return false
	}
	// Ler outra vez nao muda nada; o que muda so se aceita uma vez.
	return r.Method == http.MethodGet || r.Method == http.MethodHead || signing.Seen.Fresh(p.ID, signature, timestamp, now)
}

// WriteSigned responde em JSON com a assinatura do emparelhamento, para o
// celular so confiar em quem tem a chave (o canal direto e HTTP).
func WriteSigned(w http.ResponseWriter, r *http.Request, p model.Pairing, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	timestamp := time.Now().Unix()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(signing.HeaderTimestamp, strconv.FormatInt(timestamp, 10))
	w.Header().Set(signing.HeaderSignature, signing.Sign(p.SharedKey, signing.ResponseMethod, r.URL.Path, timestamp, body))
	_, _ = w.Write(body)
}

// SignedAt confere a assinatura de um pedido que ja chegou ao fim, contando a
// janela de tempo a partir de quando o pedido comecou (uma transferencia
// longa nao pode falhar por demorar).
func SignedAt(p model.Pairing, method, path, timestamp, signature string, body []byte, started time.Time) error {
	return signing.Verify(p.SharedKey, method, path, timestamp, signature, body, started)
}
