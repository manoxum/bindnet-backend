package signing

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Segunda versao da assinatura entre nos. Alem do que a primeira cobre, diz quem
// assina (quem pediu o emparelhamento ou quem o aceitou), leva um numero que so
// serve uma vez, e a resposta cobre a prova do pedido a que responde: nao se pode
// devolver um pedido a quem o fez, repeti-lo, nem trocar respostas.

const (
	// HeaderProof e v2.<numero>.<prova> num pedido e v2.<prova> numa resposta.
	HeaderProof = "X-Bindnet-Proof"
	// ProtocolVersion e a versao da assinatura que este no conhece.
	ProtocolVersion = 2
	proofPrefix     = "v2."
)

var errProof = errors.New("assinatura inválida")

// NewNonce faz um numero ao acaso de size bytes, em hexadecimal.
func NewNonce(size int) string {
	number := make([]byte, size)
	_, _ = rand.Read(number) // nunca falha (crypto/rand)
	return hex.EncodeToString(number)
}

func digest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// ProveRequest assina um pedido; role e o papel de quem o envia.
func ProveRequest(keyHex, role, method, path string, timestamp int64, body []byte) string {
	return proveRequest(keyHex, role, method, path, strconv.FormatInt(timestamp, 10), NewNonce(16), body)
}

func proveRequest(keyHex, role, method, path, timestamp, nonce string, body []byte) string {
	return proofPrefix + nonce + "." + mac(keyHex, "bindnet-request-v2", role, method, path, timestamp, nonce, digest(body))
}

// CheckRequest confere a prova de um pedido enviado por quem tem o papel role.
func CheckRequest(keyHex, role, method, path, timestamp, proof string, body []byte, now time.Time) error {
	if err := inWindow(timestamp, now); err != nil {
		return err
	}
	nonce, _, ok := strings.Cut(strings.TrimPrefix(proof, proofPrefix), ".")
	if !ok || len(nonce) != 32 || !hmac.Equal([]byte(proveRequest(keyHex, role, method, path, timestamp, nonce, body)), []byte(proof)) {
		return errProof
	}
	return nil
}

// ProveResponse assina a resposta ao pedido que trazia a prova request.
func ProveResponse(keyHex, role, path string, timestamp int64, request string, body []byte) string {
	return proveResponse(keyHex, role, path, strconv.FormatInt(timestamp, 10), request, body)
}

func proveResponse(keyHex, role, path, timestamp, request string, body []byte) string {
	return proofPrefix + mac(keyHex, "bindnet-response-v2", role, path, timestamp, request, digest(body))
}

// CheckResponse confere que a resposta e de quem tem o papel role e a este pedido.
func CheckResponse(keyHex, role, path, timestamp, request, proof string, body []byte, now time.Time) error {
	if err := inWindow(timestamp, now); err != nil {
		return err
	}
	if request == "" || !hmac.Equal([]byte(proveResponse(keyHex, role, path, timestamp, request, body)), []byte(proof)) {
		return errProof
	}
	return nil
}

func inWindow(raw string, now time.Time) error {
	timestamp, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return errors.New("instante da assinatura inválido")
	}
	if delta := now.Sub(time.Unix(timestamp, 0)); delta > signatureWindow || delta < -signatureWindow {
		return errors.New("assinatura fora da janela de tempo (relógios desacertados?)")
	}
	return nil
}
