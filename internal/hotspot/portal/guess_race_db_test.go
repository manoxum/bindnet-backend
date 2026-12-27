package portal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/hotspot/vouchers"
)

// Revisao: pedidos simultaneos do mesmo aparelho nao podem passar do limite de codigos errados.
func TestParallelWrongCodesStayWithinTheLimit(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	voucherGuesses = &vouchers.Guesses{}
	var checked atomic.Int32
	var wait sync.WaitGroup
	for i := range 60 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := redeemPortalVoucher(context.Background(), db, nil, nil, fmt.Sprintf("ERRADO%06d", i), "02:00:00:00:00:99", false)
			if errors.Is(err, vouchers.ErrInvalid) && !errors.Is(err, vouchers.ErrTooManyGuesses) {
				checked.Add(1)
			}
		}()
	}
	wait.Wait()
	if got := checked.Load(); got > 5 {
		t.Fatalf("%d codigos errados foram conferidos na base; o limite por aparelho e 5", got)
	}
}
