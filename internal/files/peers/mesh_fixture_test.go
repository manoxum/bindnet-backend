package peers

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/blobstore"
	"bindnet/backend/internal/files/peers/channel"
	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/permissions"
)

const (
	meshPhone  = "11111111-2222-4333-8444-555555555555"
	meshTablet = "21111111-2222-4333-8444-555555555555"
	meshGuest  = "31111111-2222-4333-8444-555555555555"
	meshOffice = "41111111-2222-4333-8444-555555555555"
)

// fakeOffice e o outro computador: tem um celular a mostra e partilha um
// ficheiro. delivered fica com o ultimo envio que recebeu.
func fakeOffice(t *testing.T, authority *sealedtest.Authority, key string, delivered *string) *httptest.Server {
	return authority.Edge(t, false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch suffix := strings.TrimPrefix(r.URL.Path, "/_bindnet/pairing/"+meshOffice+"/files/"); suffix {
		case "phones":
			_, _ = io.WriteString(w, `{"phones":[{"id":"far-phone","name":"Galaxy"}]}`)
		case "shared":
			_, _ = io.WriteString(w, `{"files":[{"id":"f1","name":"plano.pdf","sizeBytes":5}]}`)
		case "shared/f1":
			w.Header().Set("Content-Disposition", `attachment; filename=plano.pdf`)
			_, _ = io.WriteString(w, "plano")
		case "inbox":
			data, _ := io.ReadAll(r.Body)
			sum := sha256.Sum256(data)
			q := r.URL.Query()
			ts, _ := strconv.ParseInt(r.Header.Get(pairing.HeaderTimestamp), 10, 64)
			want := pairing.Sign(key, "PUT", "/api/mesh/pairing/"+meshOffice+"/files/inbox", ts, channel.Canonical(q.Get("name"), int64(len(data)), hex.EncodeToString(sum[:]), q.Get("to")))
			if want != r.Header.Get(pairing.HeaderSignature) {
				http.Error(w, "assinatura", http.StatusUnauthorized)
				return
			}
			*delivered = q.Get("to") + "/" + q.Get("name") + "/" + string(data)
		default:
			http.NotFound(w, r)
		}
	}))
}

// seedMesh limpa a base e emparelha os quatro nos do ensaio.
func seedMesh(t *testing.T, db *sql.DB, key, ca string) {
	t.Helper()
	for _, q := range []string{`DELETE FROM mesh_pairings`, `DELETE FROM shared_files`, `DELETE FROM peer_files_in`, `DELETE FROM phone_mesh_visibility`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for i, n := range []struct {
		id, name    string
		mobile, all bool
	}{{meshPhone, "Pixel", true, true}, {meshTablet, "Tablet", true, true}, {meshGuest, "Convidado", true, false}, {meshOffice, "Escritorio", false, false}} {
		if _, err := db.Exec(`INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name, shared_key, mobile, offer_enabled, offer_all, channels, peer_ca)
			VALUES ($1::uuid, 'receiver', 'active', $2, $3, $4, $5, true, $6, ARRAY['127.0.0.1:1'], $7)`, n.id, strings.Repeat(strconv.Itoa(i), 16), n.name, key, n.mobile, n.all, ca); err != nil {
			t.Fatal(err)
		}
	}
}

type watchedBody struct{ read bool }

func (b *watchedBody) Read(p []byte) (int, error) {
	b.read = true
	return copy(p, "foto"), nil
}

// Com o SHA-256 a vista, a assinatura e a prova da area de transferencia
// conferem-se antes de ler o corpo: quem nao tem a chave nao ocupa disco.
func TestAForgedUploadIsRefusedBeforeItIsStored(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := strings.Repeat("ab", 32)
	seedMesh(t, db, key, "")
	peers := NewPeers(storage.NewService(db, blobstore.New(t.TempDir())), pairing.NewService(db, "", nil))
	mux := http.NewServeMux()
	peers.RegisterPeerRoutes(mux)
	sum := sha256.Sum256([]byte("foto"))
	digest, path, now := hex.EncodeToString(sum[:]), "/api/mesh/pairing/"+meshPhone+"/files/inbox", time.Now().Unix()
	signed := channel.Canonical("a.jpg", 4, digest, "")
	good := pairing.Sign(key, "PUT", path, now, signed)
	proof := channel.ClipProof(pairing.Pairing{ID: meshPhone, SharedKey: key}, signed)
	for _, c := range []struct {
		signature, query string
		want             int
		read             bool
		off              string
	}{
		{good, "", http.StatusUpgradeRequired, false, ""}, // sem o SHA-256 anunciado nada se guarda
		{strings.Repeat("00", 32), "&sha256=" + digest, http.StatusUnauthorized, false, ""},
		{good, "&sha256=" + digest + "&clip=" + strings.Repeat("00", 32), http.StatusUnauthorized, false, ""},
		{good, "&sha256=" + digest + "&clip=" + proof, http.StatusOK, true, permissions.FilesReceive},
		{good, "&sha256=" + digest + "&clip=" + proof, http.StatusForbidden, false, permissions.FilesClipboard},
		{good, "&sha256=" + digest, http.StatusForbidden, false, "files"},
	} {
		if c.off != "" { // o dono desligou-o: recusa-se antes de ler o corpo
			if err := permissions.Save(t.Context(), db, meshPhone, true, permissions.Choices{c.off: permissions.Off}); err != nil {
				t.Fatal(err)
			}
		}
		body := &watchedBody{}
		r := httptest.NewRequest("PUT", path+"?name=a.jpg&size=4"+c.query, io.LimitReader(body, 4))
		r.ContentLength = 4
		r.Header.Set(pairing.HeaderPairingID, meshPhone)
		r.Header.Set(pairing.HeaderTimestamp, strconv.FormatInt(now, 10))
		r.Header.Set(pairing.HeaderSignature, c.signature)
		w := httptest.NewRecorder()
		if mux.ServeHTTP(w, r); w.Code != c.want || body.read != c.read {
			t.Fatalf("%q: estado %d, corpo lido: %v", c.query, w.Code, body.read)
		}
	}
}
