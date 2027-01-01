package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/meet"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/respond"
)

var errOtherID = errors.New("quem respondeu nesse endereço não tem o ID escrito; o pedido foi cancelado")

// registerIDRoutes da ao painel o ID e o nome deste Bindnet, e o interruptor «Encontrar
// pelo ID pela internet» (so com sessao).
func registerIDRoutes(mux *http.ServeMux, admin *auth.Administrator, e *engine.Engine, record recorder) {
	show := func(w http.ResponseWriter, r *http.Request) {
		me, err := e.Node.Identity(r.Context())
		if err != nil {
			respond.Error(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"id": bindnetid.Of(me.Fingerprint), "name": me.NodeName, "discoverable": e.Meet.Discoverable(r.Context())})
	}
	mux.HandleFunc("GET /api/mesh/id", auth.RequireSession(admin, show))
	mux.HandleFunc("PUT /api/mesh/id", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Discoverable *bool `json:"discoverable"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&input) != nil || input.Discoverable == nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := e.Meet.SetDiscoverable(r.Context(), *input.Discoverable); err != nil {
			respond.Error(w, err)
			return
		}
		action := "mesh_find_by_id_off"
		if *input.Discoverable {
			action = "mesh_find_by_id_on"
		}
		record(r, action, "")
		show(w, r)
	}))
}

// issueByID encontra o Bindnet do ID e pede-lhe o emparelhamento: ao alcance da busca ja,
// ou, com o interruptor ligado, procurando-o pela internet (devolve entao o encontro). O ID
// e so o localizador: se quem responder for outro, o pedido cancela-se.
func issueByID(ctx context.Context, e *engine.Engine, id string, terms model.Terms) (model.Pairing, *meet.View, error) {
	me, err := e.Node.Identity(ctx)
	if err != nil {
		return model.Pairing{}, nil, err
	}
	log := path.New()
	ctx = path.With(ctx, log)
	log.Begin(path.LAN)
	address, extra, err := bindnetid.Resolve(id, me.Fingerprint, e.Seen(ctx))
	if errors.Is(err, bindnetid.ErrNotFound) && e.Meet.Discoverable(ctx) {
		log.End(path.LAN, path.Absent)
		found, err := e.Meet.StartByID(ctx, id, terms)
		return model.Pairing{}, &found, err
	}
	if err != nil {
		return model.Pairing{}, nil, err
	}
	p, err := e.Actions.Issue(ctx, address, extra, terms)
	if err == nil && bindnetid.Of(p.PeerFingerprint) != id {
		_, _ = e.Actions.End(ctx, p.ID)
		return model.Pairing{}, nil, errOtherID
	}
	return p, nil, err
}
