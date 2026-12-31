package sampling

import (
	"database/sql"
	"fmt"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/hotspot/store/dbtx"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/sessionstore"
	"bindnet/backend/internal/hotspot/store/trafficstore"
)

// xactCommits le pg_stat_database.xact_commit. O Postgres só manda as
// estatísticas de uma sessão para a memória partilhada ao fim de um tempo
// parado ou ao desligar - por isso cada fase do teste usa a sua própria
// ligação, fechada logo a seguir às escritas, antes de ler aqui.
func xactCommits(t *testing.T, dsn string) int64 {
	t.Helper()
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var n int64
	if err := conn.QueryRow(`SELECT xact_commit FROM pg_stat_database WHERE datname = current_database()`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// oneDeviceCycleWrites e exatamente a sequencia de escritas que
// reconcileDeviceUsage faz, a parte que entrou na transacao do ciclo (ver
// device.go) - sem o resto (worker HTTP, quota/timelimit/credit, que
// ficaram de fora de proposito). Usada para medir com "db" direto (estilo
// anterior: cada escrita confirma sozinha) ou com uma "tx" partilhada
// (estilo atual).
func oneDeviceCycleWrites(q dbtx.Querier, mac string) error {
	if _, _, err := trafficstore.RecordDeviceUsage(q, mac, 1000, 2000); err != nil {
		return err
	}
	if err := sessionstore.IncrementConsumption(q, mac, 3000); err != nil {
		return err
	}
	if _, err := profilestore.EffectiveDeviceLimits(q, mac); err != nil {
		return err
	}
	return nil
}

// TestSingleTransactionCommitsLessThanAutocommitPerWrite mede, numa base
// descartavel real, a diferenca de confirmacoes (pg_stat_database.
// xact_commit) entre o estilo anterior (cada funcao confirma sozinha,
// "db" direto) e o atual (uma unica "tx" para o ciclo inteiro) - ver
// WORKSTATE.md, "Migracao da base de dados", Fase 0, item 1.
func TestSingleTransactionCommitsLessThanAutocommitPerWrite(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	const devices = 5

	// Estilo anterior: cada dispositivo, 3 escritas, cada uma confirma
	// sozinha (autocommit do *sql.DB) - mais a global, tambem autocommit.
	// Ligacao propria, fechada logo a seguir (ver openFreshConn).
	before := xactCommits(t, dsn)
	func() {
		oldDB, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer oldDB.Close()
		if _, _, err := trafficstore.RecordGlobalUsage(oldDB, 1000, 2000); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < devices; i++ {
			if err := oneDeviceCycleWrites(oldDB, fmt.Sprintf("aa:bb:cc:dd:ee:%02x", i)); err != nil {
				t.Fatal(err)
			}
		}
	}()
	oldStyleCommits := xactCommits(t, dsn) - before

	// Estilo atual: tudo dentro de uma unica transacao, confirmada so no fim.
	before = xactCommits(t, dsn)
	func() {
		newDB, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer newDB.Close()
		tx, err := newDB.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := trafficstore.RecordGlobalUsage(tx, 1000, 2000); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < devices; i++ {
			if err := oneDeviceCycleWrites(tx, fmt.Sprintf("aa:bb:cc:dd:ee:%02x", i+devices)); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}()
	newStyleCommits := xactCommits(t, dsn) - before

	t.Logf("ciclo com %d dispositivos: estilo anterior = %d confirmacoes, estilo atual = %d confirmacao(oes)",
		devices, oldStyleCommits, newStyleCommits)
	// Cada fase abre a sua propria ligacao (ver acima), que por si só já
	// gasta algumas confirmacoes de configuracao da sessao - por isso a
	// comparacao e por ordem de grandeza, nunca "exatamente 1": o que
	// importa e que o estilo novo confirme uma fracao pequena do que o
	// antigo confirmava para o mesmo trabalho.
	if newStyleCommits*5 >= oldStyleCommits {
		t.Fatalf("a transacao unica devia confirmar bem menos vezes (pelo menos 5x menos): anterior=%d atual=%d", oldStyleCommits, newStyleCommits)
	}
}
