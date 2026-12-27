package handover

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/backup/settings"
)

func TestDeliverAndConfirm(t *testing.T) {
	service, db, mux := fixture(t, okBuild)
	ctx := context.Background()
	if got := call(mux, "", "/backup", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("sem token: %d", got)
	}
	if got := call(mux, tokenWithout, "/backup", "").Code; got != http.StatusForbidden {
		t.Fatalf("sem permissao: %d", got)
	}
	delivered := call(mux, tokenWith, "/backup", "")
	digest := sha256.Sum256(delivered.Body.Bytes())
	sum, id := hex.EncodeToString(digest[:]), delivered.Header().Get("X-Backup-Id")
	if delivered.Code != http.StatusOK || delivered.Header().Get("X-Backup-Sha256") != sum || !handoverID.MatchString(id) {
		t.Fatalf("entrega: %d %v", delivered.Code, delivered.Header())
	}
	if service.Suspended(ctx) {
		t.Fatal("entregar nao chega: o Bindnet tem de continuar com as suas copias")
	}
	next := time.Now().Add(24 * time.Hour)
	if got := call(mux, tokenWith, "/backup/"+id+"/result", stored(strings.Repeat("0", 64), next)).Code; got != http.StatusConflict {
		t.Fatalf("outra soma: %d", got)
	}
	if got := call(mux, tokenWith, "/backup/"+id+"/result", stored(sum, next)).Code; got != http.StatusNoContent {
		t.Fatalf("confirmacao: %d", got)
	}
	if got := call(mux, tokenWith, "/backup/"+id+"/result", stored(sum, next)).Code; got != http.StatusConflict {
		t.Fatalf("segunda confirmacao: %d", got)
	}
	if !service.Suspended(ctx) {
		t.Fatal("com a copia guardada o agendamento devia esperar")
	}
	// Passado o prazo, o Bindnet volta a fazer as suas e avisa uma so vez.
	service.now = func() time.Time { return time.Now().Add(49 * time.Hour) }
	if service.Suspended(ctx) {
		t.Fatal("fora do prazo o agendamento tem de voltar")
	}
	var alerted sql.NullTime
	if err := db.QueryRow(`SELECT external_alerted_at FROM backup_config WHERE id = 1`).Scan(&alerted); err != nil || !alerted.Valid {
		t.Fatalf("aviso por gravar: %v", err)
	}
	// Retirar a permissao devolve logo as copias ao Bindnet.
	service.now = time.Now
	if _, err := db.Exec(`UPDATE integration_tokens SET backup_allowed_at = NULL`); err != nil {
		t.Fatal(err)
	}
	if service.Suspended(ctx) {
		t.Fatal("sem permissao nao pode haver suspensao")
	}
}

func TestBusyAndLimit(t *testing.T) {
	_, _, mux := fixture(t, func(context.Context) (string, []byte, error) { return "", nil, ErrBusy })
	if got := call(mux, tokenWith, "/backup", ""); got.Code != http.StatusConflict || got.Header().Get("Retry-After") == "" {
		t.Fatalf("ocupado: %d", got.Code)
	}
	_, _, mux = fixture(t, func(context.Context) (string, []byte, error) { return "", nil, fmt.Errorf("senha da base") })
	if got := call(mux, tokenWith, "/backup", ""); got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), "senha") {
		t.Fatalf("falha: %d %s", got.Code, got.Body)
	}
	_, _, mux = fixture(t, okBuild)
	for i := 0; i < maxPerHour; i++ {
		if got := call(mux, tokenWith, "/backup", "").Code; got != http.StatusOK {
			t.Fatalf("copia %d: %d", i, got)
		}
	}
	if got := call(mux, tokenWith, "/backup", "").Code; got != http.StatusTooManyRequests {
		t.Fatalf("limite: %d", got)
	}
}

func TestGeneratedPassphrase(t *testing.T) {
	_, db, _ := fixture(t, okBuild)
	ctx := context.Background()
	created, err := settings.EnsurePassphrase(ctx, db)
	if err != nil || !created {
		t.Fatalf("gerar: %v %v", created, err)
	}
	passphrase, err := settings.PendingPassphrase(ctx, db)
	if err != nil || len(passphrase) != 35 {
		t.Fatalf("por confirmar: %q %v", passphrase, err)
	}
	if created, err := settings.EnsurePassphrase(ctx, db); created || err != nil {
		t.Fatalf("nunca troca a que existe: %v %v", created, err)
	}
	if err := settings.ConfirmPassphrase(ctx, db, "00000"); err != settings.ErrWrongGroup {
		t.Fatalf("grupo errado: %v", err)
	}
	if err := settings.ConfirmPassphrase(ctx, db, strings.ToLower(passphrase[30:])); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.PendingPassphrase(ctx, db); err != settings.ErrNothingPending {
		t.Fatalf("depois de confirmada nao volta a sair: %v", err)
	}
}
