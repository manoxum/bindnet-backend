package protocol

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/signing"
)

// signedPrefix: o caminho assinado e sempre o canonico, tambem pelo gateway.
const signedPrefix = "/api/mesh/pairing"

// Verified confere a assinatura do pedido com a chave partilhada e recusa a
// copia de um pedido que ja foi aceite, leituras incluidas: algumas mudam de
// protocolo e abrem uma ligacao (ver signing.Replays). A assinatura antiga so
// serve a quem nunca mostrou conhecer a nova.
func Verified(r *http.Request, p model.Pairing, body []byte) bool {
	if p.SharedKey == "" || r.Header.Get(signing.HeaderPairingID) != p.ID {
		return false
	}
	timestamp, signature, now := r.Header.Get(signing.HeaderTimestamp), r.Header.Get(signing.HeaderSignature), time.Now()
	proof := r.Header.Get(signing.HeaderProof)
	if proof == "" {
		return p.SignatureVersion < signing.ProtocolVersion &&
			signing.Verify(p.SharedKey, r.Method, r.URL.Path, timestamp, signature, body, now) == nil &&
			signing.Seen.Fresh(p.ID, signature, timestamp, now)
	}
	if signing.CheckRequest(p.SharedKey, p.PeerRole(), r.Method, r.URL.Path, timestamp, proof, body, now) != nil {
		return false
	}
	if p.SignatureVersion < signing.ProtocolVersion {
		// Sem a prova nova, a copia deste pedido tambem nao pode servir.
		signing.Seen.Fresh(p.ID, signature, timestamp, now)
	}
	return signing.Seen.Once(p.ID, proof, timestamp, now)
}

// SignRequest assina um pedido das duas maneiras: um no antigo so le a primeira.
func SignRequest(header http.Header, p model.Pairing, method, path string, body []byte) {
	timestamp := time.Now().Unix()
	header.Set(signing.HeaderPairingID, p.ID)
	header.Set(signing.HeaderTimestamp, strconv.FormatInt(timestamp, 10))
	header.Set(signing.HeaderSignature, signing.Sign(p.SharedKey, method, path, timestamp, body))
	header.Set(signing.HeaderProof, signing.ProveRequest(p.SharedKey, p.OwnRole(), method, path, timestamp, body))
}

// CheckAnswer confere a resposta ao pedido que levou a prova request.
func CheckAnswer(header http.Header, p model.Pairing, path, request string, body []byte) error {
	timestamp, proof := header.Get(signing.HeaderTimestamp), header.Get(signing.HeaderProof)
	if proof == "" && p.SignatureVersion < signing.ProtocolVersion {
		return signing.Verify(p.SharedKey, signing.ResponseMethod, path, timestamp, header.Get(signing.HeaderSignature), body, time.Now())
	}
	return signing.CheckResponse(p.SharedKey, p.PeerRole(), path, timestamp, request, proof, body, time.Now())
}

// WriteSigned responde em JSON com a assinatura do emparelhamento, para o outro
// lado so confiar em quem tem a chave. So para pedidos ja conferidos.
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
	if request := r.Header.Get(signing.HeaderProof); request != "" {
		w.Header().Set(signing.HeaderProof, signing.ProveResponse(p.SharedKey, p.OwnRole(), r.URL.Path, timestamp, request, body))
	}
	_, _ = w.Write(body)
}

// SignedAt confere a assinatura de um envio, contando a janela de tempo a partir de
// quando o pedido comecou (uma transferencia longa nao pode falhar por demorar).
// body e o que a assinatura cobre. A antiga so serve a quem nunca mostrou a nova.
func SignedAt(r *http.Request, p model.Pairing, body []byte, started time.Time) error {
	timestamp, proof := r.Header.Get(signing.HeaderTimestamp), r.Header.Get(signing.HeaderProof)
	if proof == "" && p.SignatureVersion < signing.ProtocolVersion {
		return signing.Verify(p.SharedKey, r.Method, r.URL.Path, timestamp, r.Header.Get(signing.HeaderSignature), body, started)
	}
	if err := signing.CheckRequest(p.SharedKey, p.PeerRole(), r.Method, r.URL.Path, timestamp, proof, body, started); err != nil {
		return err
	}
	if !signing.Seen.Once(p.ID, proof, timestamp, started) {
		return errors.New("este pedido já foi feito")
	}
	return nil
}
