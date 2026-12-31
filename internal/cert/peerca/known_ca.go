package peerca

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"bindnet/backend/internal/cert/authority"
)

// Known procura, pela impressão digital, entre a CA deste nó e as que os nós emparelhados
// entregaram no emparelhamento. Nunca vai buscar nada à rede.
func Known(db *sql.DB, own string) authority.KnownCA {
	return known(own, func(ctx context.Context) (map[string]string, error) { return knownPeerHosts(ctx, db) })
}

func known(own string, hosts func(context.Context) (map[string]string, error)) authority.KnownCA {
	return func(ctx context.Context, fingerprint string) (string, bool, error) {
		matches := func(ca string) bool {
			found, err := authority.Fingerprint(ca)
			return err == nil && found == strings.ToLower(fingerprint)
		}
		if matches(own) {
			return own, true, nil
		}
		peers, err := hosts(ctx)
		if err != nil {
			return "", false, err
		}
		for _, ca := range peers {
			if matches(ca) {
				return ca, true, nil
			}
		}
		return "", false, nil
	}
}

// RegisterKnownRoute entrega, sem sessão, uma CA conhecida (é pública) ao programa do
// Bindnet que a pessoa vai confirmar.
func RegisterKnownRoute(mux *http.ServeMux, lookup authority.KnownCA) {
	mux.HandleFunc("GET /api/mesh/ca/known/{fingerprint}", func(w http.ResponseWriter, r *http.Request) {
		ca, found, err := lookup(r.Context(), r.PathValue("fingerprint"))
		if err != nil {
			http.Error(w, "não foi possível consultar as CAs", http.StatusInternalServerError)
			return
		}
		if !found {
			http.Error(w, "CA desconhecida", http.StatusNotFound)
			return
		}
		authority.ServeCertificate(w, ca, "bindnet-ca.crt")
	})
}
