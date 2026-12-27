package credittrace

import (
	"testing"
	"time"

	"github.com/ostafen/clover"

	"bindnet/backend/internal/platform/leanclover"
)

func TestPurgeRemovesMoreThanOneTransactionHolds(t *testing.T) {
	db, err := leanclover.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.CreateCollection(creditTraceCollection); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-creditTraceRetention() - time.Hour).UnixMilli()
	for i := range 20_000 {
		doc := clover.NewDocument()
		doc.Set("createdAt", old)
		if i == 0 {
			doc.Set("createdAt", time.Now().UnixMilli())
		}
		if _, err := db.InsertOne(creditTraceCollection, doc); err != nil {
			t.Fatal(err)
		}
	}
	(&Client{db: db}).purgeExpired()
	left, err := db.Query(creditTraceCollection).FindAll()
	if err != nil || len(left) != 1 {
		t.Fatalf("sobraram %d, erro %v", len(left), err)
	}
}
