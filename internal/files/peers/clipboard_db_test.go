package peers

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/blobstore"
	"bindnet/backend/internal/files/peers/channel"
	"bindnet/backend/internal/files/peers/mailbox"
	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/pairing"
)

// O que vai para a area de transferencia chega marcado, so com prova de quem
// enviou, e nao fica guardado depois de copiado nem depois do prazo.
func TestClipboardSharing(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := strings.Repeat("ab", 32)
	seedMesh(t, db, key, "")
	svc := storage.NewService(db, blobstore.New(t.TempDir()))
	peers := NewPeers(svc, pairing.NewService(db, "", nil))
	mux := http.NewServeMux()
	peers.RegisterPeerRoutes(mux)
	call := func(id, method, suffix, query string, signed []byte, body string) (int, string) {
		path := "/api/mesh/pairing/" + id + "/files/" + suffix
		r := httptest.NewRequest(method, path+query, strings.NewReader(body))
		now := time.Now().Unix()
		r.Header.Set(pairing.HeaderPairingID, id)
		r.Header.Set(pairing.HeaderTimestamp, strconv.FormatInt(now, 10))
		r.Header.Set(pairing.HeaderSignature, pairing.Sign(key, method, path, now, signed))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	// send imita o app; proof vazio usa a prova certa.
	send := func(name, body, to, proof string) int {
		sum := sha256.Sum256([]byte(body))
		signed := channel.Canonical(name, int64(len(body)), hex.EncodeToString(sum[:]), to)
		if proof == "" {
			proof = channel.ClipProof(pairing.Pairing{ID: meshPhone, SharedKey: key}, signed)
		}
		query := url.Values{"name": {name}, "size": {strconv.Itoa(len(body))}, channel.ClipQuery: {proof}, channel.DigestParam: {hex.EncodeToString(sum[:])}}
		if to != "" {
			query.Set("to", to)
		}
		code, _ := call(meshPhone, "PUT", "inbox", "?"+query.Encode(), signed, body)
		return code
	}
	if code := send("nota.txt", "segredo", "", "00"); code != http.StatusUnauthorized {
		t.Fatalf("prova errada = %d", code)
	}

	// Celular para este computador: copia-se sem passar pela lista de ficheiros.
	if code := send("nota.txt", "segredo", "", ""); code != http.StatusOK {
		t.Fatalf("enviar = %d", code)
	}
	inbox, err := mailbox.ListReceived(ctx, db)
	if err != nil || len(inbox) != 1 || !inbox[0].Clipboard {
		t.Fatalf("caixa = %+v %v", inbox, err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.SetPathValue("id", inbox[0].ID)
	w := httptest.NewRecorder()
	if peers.clipContent(w, r); w.Code != 200 || w.Body.String() != "segredo" {
		t.Fatalf("conteudo = %d %q", w.Code, w.Body)
	}

	// Para outro celular, por aqui: apaga-se quando ele confirma, e so ele.
	if err := mailbox.SetMeshVisible(ctx, db, meshTablet, true); err != nil {
		t.Fatal(err)
	}
	if code := send("nota.txt", "segredo", meshTablet, ""); code != http.StatusOK {
		t.Fatalf("reencaminhar = %d", code)
	}
	list := func() []mailbox.PhoneFile {
		_, body := call(meshTablet, "GET", "shared", "", nil, "")
		var out struct{ Files []mailbox.PhoneFile }
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatal(err)
		}
		return out.Files
	}
	waiting := list()
	if len(waiting) != 1 || !waiting[0].Clipboard || waiting[0].From != "Pixel" {
		t.Fatalf("lista do celular = %+v", waiting)
	}
	if shown, err := storage.ListFiles(ctx, db, "", false); err != nil || len(shown) != 0 {
		t.Fatalf("o painel nao devia listar %+v %v", shown, err)
	}
	if code, body := call(meshTablet, "GET", "shared/"+waiting[0].ID, "", nil, ""); code != 200 || body != "segredo" {
		t.Fatalf("descarregar = %d %q", code, body)
	}
	for id, want := range map[string]int{meshPhone: http.StatusNotFound, meshTablet: http.StatusOK} {
		if code, _ := call(id, "DELETE", "shared/"+waiting[0].ID, "", nil, ""); code != want {
			t.Fatalf("apagar por %s = %d", id, code)
		}
	}
	if left := list(); len(left) != 0 {
		t.Fatalf("devia ter sido apagado: %+v", left)
	}

	// O que ninguem copia desaparece no fim do prazo; o recente fica.
	if code := send("outra.txt", "recente", meshTablet, ""); code != http.StatusOK {
		t.Fatal(code)
	}
	if _, err := db.Exec(`UPDATE peer_files_in SET created_at = created_at - INTERVAL '25 hours'`); err != nil {
		t.Fatal(err)
	}
	if err := peers.dropExpiredClips(ctx); err != nil {
		t.Fatal(err)
	}
	if inbox, _ := mailbox.ListReceived(ctx, db); len(inbox) != 0 || len(list()) != 1 {
		t.Fatalf("prazo: caixa %+v, celular %+v", inbox, list())
	}
	if _, err := svc.Blobs.Open(storage.Bucket, inbox[0].ObjectKey); err == nil {
		t.Fatal("o conteudo devia ter saido do disco")
	}
}
