// Package panel expõe o router do cliente (fase 2 de docs/SoT/router.md) ao
// painel: credenciais, lista de clientes e filtro por MAC. Só a família
// Huawei por agora - a única com conector implementado
// (internal/routerconn/huawei).
package panel

import (
	"database/sql"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/routerconn"
	"bindnet/backend/internal/routerconn/huawei"
)

// errFirstSaveIncomplete: na primeira configuração não há nada guardado
// para manter - host, porta, utilizador e senha têm todos de vir no pedido.
var errFirstSaveIncomplete = errors.New("primeira configuração do router: indique endereço, porta, utilizador e senha")

// RegisterRoutes regista as rotas do router do cliente (fase 2), atrás de
// sessão de administrador, como as do hotspot.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, auditClient *audit.Client) {
	store := routerconn.Store{DB: db, Key: routerconn.Keyfile(routerconn.DefaultKeyPath)}
	conn := huawei.Connector{Store: store}
	registerCredentialsRoutes(mux, admin, store, auditClient)
	registerClientRoutes(mux, admin, conn, auditClient)
}
