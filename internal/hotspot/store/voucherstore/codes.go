// Package voucherstore gera os codigos dos vouchers e grava-os.
//
// store/voucherstore/codes.go gera os identificadores aleatorios usados
// por vouchers e lotes (services/bindnet-backend/internal/hotspot/vouchers/routes.go e
// vouchers/batches.go).
package voucherstore

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
)

// generateVoucherCode gera um codigo de 12 caracteres hexadecimais
// (48 bits de entropia via crypto/rand, mesma primitiva usada em
// admin.go para segredos), formatado em grupos de 4 pra facilitar
// digitacao manual: XXXX-XXXX-XXXX.
func generateVoucherCode() (string, error) {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	hexCode := strings.ToUpper(hex.EncodeToString(raw))
	return hexCode[0:4] + "-" + hexCode[4:8] + "-" + hexCode[8:12], nil
}

// GenerateBatchID gera um identificador de 16 caracteres
// hexadecimais (64 bits de entropia via crypto/rand) para uso na URL
// da pagina de detalhe do lote - sem os hifens do codigo do voucher
// porque este nao e digitado manualmente por ninguem.
func GenerateBatchID() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// Insert grava um voucher novo do lote. Uma colisao de codigo (extremamente
// improvavel) tenta outro; ON CONFLICT evita que ela estrague a transacao.
func Insert(tx *sql.Tx, batchID string, terms Terms, note string) (Voucher, error) {
	for attempt := 0; attempt < 5; attempt++ {
		code, err := generateVoucherCode()
		if err != nil {
			return Voucher{}, err
		}
		v := Voucher{Code: code, BatchID: batchID, Terms: terms, Note: note}
		err = tx.QueryRow(`
			INSERT INTO hotspot_vouchers (code, batch_id, amount_bytes, note, profile_id, activation_expires_at,
			                              subscription_duration_value, subscription_duration_unit)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8)
			ON CONFLICT (code) DO NOTHING
			RETURNING status, created_at
		`, code, batchID, terms.AmountBytes, note, terms.ProfileID, terms.ActivationExpiresAt,
			terms.SubscriptionDurationValue, terms.SubscriptionDurationUnit).Scan(&v.Status, &v.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		return v, err
	}
	return Voucher{}, errors.New("falha ao gerar codigo de voucher unico")
}
