package panel

import (
	"context"
	"errors"
	"net/http"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/respond"
)

var errOtherID = errors.New("quem respondeu nesse endereço não tem o ID escrito; o pedido foi cancelado")

// registerIDRoutes da ao painel o ID e o nome deste Bindnet (so com sessao).
func registerIDRoutes(mux *http.ServeMux, admin *auth.Administrator, e *engine.Engine) {
	mux.HandleFunc("GET /api/mesh/id", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		me, err := e.Node.Identity(r.Context())
		if err != nil {
			respond.Error(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]string{"id": bindnetid.Of(me.Fingerprint), "name": me.NodeName})
	}))
}

// issueByID encontra o Bindnet do ID e pede-lhe o emparelhamento. O ID e so o
// localizador: se quem responder for outro, o pedido cancela-se.
func issueByID(ctx context.Context, e *engine.Engine, id string, terms model.Terms) (model.Pairing, error) {
	me, err := e.Node.Identity(ctx)
	if err != nil {
		return model.Pairing{}, err
	}
	address, extra, err := bindnetid.Resolve(id, me.Fingerprint, e.Seen(ctx))
	if err != nil {
		return model.Pairing{}, err
	}
	p, err := e.Actions.Issue(ctx, address, extra, terms)
	if err == nil && bindnetid.Of(p.PeerFingerprint) != id {
		_, _ = e.Actions.End(ctx, p.ID)
		return model.Pairing{}, errOtherID
	}
	return p, err
}
