package phone

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"bindnet/backend/internal/pairing"
)

// cuts e o aviso a quem pede por cima do proprio hotspot.
const cuts = "Está ligado por este hotspot: ao desligar perde a ligação ao computador e não o pode voltar a ligar daqui."

func (s *service) show(c call) {
	v, err := current(s.machine, c.r, pairing.RequestSource(c.r))
	if err != nil {
		http.Error(c.w, err.Error(), http.StatusBadGateway)
		return
	}
	c.answer(v)
}

func (s *service) password(c call) {
	config, err := s.machine.Config(c.r.Context())
	if err != nil {
		http.Error(c.w, err.Error(), http.StatusInternalServerError)
		return
	}
	if config["HOTSPOT_LINK"] == "wired" || config["WIFI_OPEN"] == "true" {
		http.Error(c.w, "esta rede não tem senha", http.StatusConflict)
		return
	}
	s.audit(c, "hotspot_password_shown", nil)
	c.w.Header().Set("Cache-Control", "no-store")
	c.answer(map[string]string{"password": config["WIFI_PASSWORD"]})
}

func (s *service) start(c call) {
	if status, err := s.machine.Start(); err != nil {
		http.Error(c.w, err.Error(), status)
		return
	}
	s.audit(c, "hotspot_started", nil)
	s.show(c)
}

func (s *service) stop(c call) {
	var input struct {
		ConfirmSelfCut bool `json:"confirmSelfCut"`
	}
	if json.Unmarshal(c.body, &input) != nil {
		http.Error(c.w, "corpo inválido", http.StatusBadRequest)
		return
	}
	v, err := current(s.machine, c.r, pairing.RequestSource(c.r))
	if (err != nil || v.ViaHotspot) && !input.ConfirmSelfCut {
		http.Error(c.w, cuts, http.StatusConflict)
		return
	}
	problems, err := s.machine.Stop()
	if err != nil {
		http.Error(c.w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(c, "hotspot_stopped", nil)
	if len(problems) > 0 {
		http.Error(c.w, "hotspot marcado como parado, mas com falhas: "+strings.Join(problems, "; "), http.StatusBadGateway)
		return
	}
	c.answer(view{Allowed: true, State: "off"})
}

func (s *service) audit(c call, event string, details map[string]any) {
	// Sem o contexto do pedido: a ligacao pode cair com o proprio pedido.
	s.record(context.WithoutCancel(c.r.Context()), event, c.actor(), details)
}
