package remotecontrol

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/remotecontrol/phonedevices"
	"bindnet/backend/internal/remotecontrol/resume"
)

// debugLife: passado este tempo o pedido deixa de ir ao agente.
const debugLife = 30 * time.Second

// DebugAsk e o ultimo pedido para ligar ou desligar a depuracao de um celular. At,
// em milissegundos, diz ao agente que e um pedido novo.
type DebugAsk struct {
	At int64 `json:"at"`
	On bool  `json:"on"`
}

// debugAsks guarda o pedido de cada no, so em memoria.
type debugAsks struct {
	mu    sync.Mutex
	byID  map[string]DebugAsk
	stamp int64
}

func (d *debugAsks) put(id string, on bool, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.byID == nil {
		d.byID = map[string]DebugAsk{}
	}
	// Dois pedidos no mesmo milissegundo sao dois pedidos.
	d.stamp = max(now.UnixMilli(), d.stamp+1)
	d.byID[id] = DebugAsk{At: d.stamp, On: on}
}

// ask devolve o pedido ainda fresco; nil se nao ha.
func (d *debugAsks) ask(id string, now time.Time) *DebugAsk {
	d.mu.Lock()
	defer d.mu.Unlock()
	asked, found := d.byID[id]
	if !found || now.UnixMilli()-asked.At > debugLife.Milliseconds() {
		delete(d.byID, id)
		return nil
	}
	return &asked
}

// AskDebug pede ao agente que ligue ou desligue a depuracao de um celular que controlamos.
func (s *Service) AskDebug(ctx context.Context, id string, on bool) (Node, error) {
	found, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	node := newNode(found.pairing, found.grant, time.Now())
	if !node.Mobile || node.State != StateActive || node.Mode == ModeReceive {
		return Node{}, errors.New("não há uma sessão de controle deste celular")
	}
	if s.Status() == nil {
		return Node{}, errors.New("abra o programa Bindnet neste computador e entre na sessão")
	}
	s.debugs.put(id, on, time.Now())
	s.wake()
	return node, nil
}

func registerDebug(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	mux.HandleFunc("PUT /api/remote-control/nodes/{id}/debug", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			On bool `json:"on"`
		}
		if !decode(w, r, &body) {
			return
		}
		node, err := s.AskDebug(r.Context(), r.PathValue("id"), body.On)
		if err == nil {
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "remote_control_debug", user, map[string]any{"section": "remote-control", "id": node.ID, "on": body.On})
		}
		reply(w, node, err)
	}))
}

// Sessions diz quem retoma sem perguntar.
func (s *Service) Sessions() *resume.Guard { return s.sessions }

// Devices sao a camara e o micro dos celulares.
func (s *Service) Devices() *phonedevices.Service { return s.devices }
