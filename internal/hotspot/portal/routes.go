// Package portal e o portal do cliente: estado, vouchers e mensagens.
//
// portal/routes.go expoe as unicas rotas do hotspot que nao exigem
// sessao autenticada - a pagina de autoatendimento que um dispositivo
// conectado ao Wi-Fi acessa sozinho (sem login) para ver seu
// saldo/cota e resgatar um voucher. Mesmo precedente de
// GET /api/mesh/ca (services/bindnet-backend/certificates.go): uma excecao
// deliberada e restrita, nunca uma rota generica sem protecao. O MAC
// do chamador nunca vem do corpo/query - e sempre resolvido no
// servidor a partir do IP de origem, cruzado com a lista de clientes
// ao vivo do worker (mesma funcao ja usada por todo o resto do
// hotspot, connected.List).
package portal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/hotspot/credit"
	"bindnet/backend/internal/hotspot/credit/ledger"
	"bindnet/backend/internal/hotspot/vouchers"
	"bindnet/backend/internal/hotspot/vouchers/redemption"
	"bindnet/backend/internal/workerapi"
)

type hotspotPortalRedeemRequest struct {
	Code string `json:"code"`
	// ConfirmSwitch: a pessoa ja aceitou perder o perfil que tem.
	ConfirmSwitch bool `json:"confirmSwitch"`
}

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, worker *workerapi.Client, audit *audit.Client) {
	mux.HandleFunc("GET /api/hotspot/portal/me", func(w http.ResponseWriter, r *http.Request) {
		mac, err := resolvePortalMAC(r.Context(), r, db, worker)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		response, err := portalMeResponse(r.Context(), db, worker, mac)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	})

	mux.HandleFunc("POST /api/hotspot/portal/vouchers/redeem", func(w http.ResponseWriter, r *http.Request) {
		mac, err := resolvePortalMAC(r.Context(), r, db, worker)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		var req hotspotPortalRedeemRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Code) == "" {
			http.Error(w, "campo 'code' obrigatorio", http.StatusBadRequest)
			return
		}
		result, err := redeemPortalVoucher(r.Context(), db, worker, audit, req.Code, mac, req.ConfirmSwitch)
		var conflict *redemption.Conflict
		if errors.As(err, &conflict) {
			// O campo "conflict" distingue este 409 do de codigo invalido.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(conflict)
			return
		}
		if errors.Is(err, vouchers.ErrInvalid) || errors.Is(err, vouchers.ErrNotSpent) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(credit.NewResponse(result.Account, result.LimitType))
	})

	mux.HandleFunc("GET /api/hotspot/portal/credit/history", func(w http.ResponseWriter, r *http.Request) {
		mac, err := resolvePortalMAC(r.Context(), r, db, worker)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		entries, err := ledger.ListHistory(db, mac, ledger.HistoryLimit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(entries)
	})

	registerHotspotPortalMessageRoutes(mux, db, worker)
}

// voucherGuesses: o codigo tem 48 bits e o portal nao pede sessao.
var voucherGuesses = &vouchers.Guesses{}

// redeeming: um resgate de cada vez. Sem isto, pedidos simultaneos passavam todos
// por Blocked antes de o primeiro erro contar, e o limite nao travava ninguem.
var redeeming sync.Mutex

func redeemPortalVoucher(ctx context.Context, db *sql.DB, worker *workerapi.Client, audit *audit.Client, code, mac string, confirmSwitch bool) (redemption.Result, error) {
	redeeming.Lock()
	defer redeeming.Unlock()
	now := time.Now()
	if voucherGuesses.Blocked(mac, now) {
		return redemption.Result{}, vouchers.ErrTooManyGuesses
	}
	result, err := redemption.Redeem(ctx, db, worker, strings.TrimSpace(code), mac, confirmSwitch)
	if errors.Is(err, vouchers.ErrInvalid) {
		voucherGuesses.Wrong(mac, now)
	}
	if err == nil {
		audit.Record(ctx, "voucher_redeemed", mac, map[string]any{"code": code})
		for _, event := range result.Events {
			audit.Record(ctx, event.Type, mac, event.Details)
		}
	}
	return result, err
}
