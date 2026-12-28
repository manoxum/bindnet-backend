package mobileportal

import (
	"bindnet/backend/internal/platform/domain"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"bindnet/backend/internal/hotspot"
	"bindnet/backend/internal/pairing"
)

// redeem resgata um voucher em nome do celular. ConfirmSwitch ausente quer
// dizer um app antigo, que nao sabe mostrar a pergunta: recebe um texto a
// explicar o que fazer. O app novo recebe a pergunta numa resposta assinada.
func (h handler) redeem(w http.ResponseWriter, r *http.Request, p pairing.Pairing, body []byte) {
	var input struct {
		Code          string `json:"code"`
		ConfirmSwitch *bool  `json:"confirmSwitch"`
	}
	if json.Unmarshal(body, &input) != nil || strings.TrimSpace(input.Code) == "" {
		http.Error(w, "indique o código do voucher", http.StatusBadRequest)
		return
	}
	mac, ok := h.portal.Identify(r.Context(), pairing.RequestSource(r))
	if !ok {
		http.Error(w, errAway, http.StatusConflict)
		return
	}
	err := h.portal.Redeem(r.Context(), mac, input.Code, input.ConfirmSwitch != nil && *input.ConfirmSwitch)
	var conflict *hotspot.VoucherConflict
	switch message, refused := hotspot.VoucherRefusal(err); {
	case err == nil:
		h.answer(w, r, p, mac, nil)
	case errors.As(err, &conflict) && input.ConfirmSwitch != nil:
		h.answer(w, r, p, mac, conflict)
	case errors.As(err, &conflict):
		http.Error(w, "o voucher não foi gasto: ele troca o seu perfil "+conflict.CurrentProfileName+" por "+conflict.TargetProfileName+
			". Para confirmar, atualize o app ou abra "+domain.Portal()+" no navegador", http.StatusConflict)
	case refused:
		http.Error(w, message, http.StatusConflict)
	default:
		h.fail(w, p, err)
	}
}
