package vouchers

import (
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/profilestore"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestIssueForProfile(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`TRUNCATE hotspot_vouchers, hotspot_voucher_batches, hotspot_device_subscriptions`); err != nil {
		t.Fatal(err)
	}
	ceiling := int64(10)
	profile := func(name, limitType string, plafond *int64) string {
		_, _ = db.Exec(`DELETE FROM hotspot_profiles WHERE name = $1`, name)
		p, err := profilestore.InsertProfile(db, profilestore.ProfileRequest{Name: name, Limits: limitstore.Limits{LimitType: limitType}, CreditPlafondBytes: plafond})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	credit, free, custom := profile("Emissão crédito", "credit", &ceiling), profile("Emissão livre", "unlimited", nil), profile("Emissão própria", "custom", nil)
	zero, seven, thirty := 0, 7, 30
	for name, req := range map[string]hotspotVoucherIssueRequest{
		"sem perfil":            {AmountBytes: 5},
		"perfil que não existe": {ProfileID: "11111111-2222-3333-4444-555555555555"},
		"id partido":            {ProfileID: "x' OR 1=1"},
		"perfil personalizado":  {ProfileID: custom},
		"valor sem crédito":     {ProfileID: free, AmountBytes: 5},
		"valor acima do teto":   {ProfileID: credit, AmountBytes: 11},
		"valor negativo":        {ProfileID: credit, AmountBytes: -1},
		"validade zero":         {ProfileID: free, ActivationValidityDays: &zero},
		"duração zero":          {ProfileID: free, SubscriptionDurationValue: &zero},
		"unidade desconhecida":  {ProfileID: free, SubscriptionDurationValue: &seven, SubscriptionDurationUnit: "year"},
		"lote grande demais":    {ProfileID: free, Quantity: 101},
	} {
		if _, _, err := issueVoucherBatch(db, req); !errors.Is(err, errIssue) {
			t.Errorf("%s: %v", name, err)
		}
	}
	batch, issued, err := issueVoucherBatch(db, hotspotVoucherIssueRequest{ProfileID: credit, AmountBytes: 5, Quantity: 3,
		ActivationValidityDays: &thirty, SubscriptionDurationValue: &seven, SubscriptionDurationUnit: "week", Note: " revenda "})
	if err != nil || len(issued) != 3 || time.Until(*batch.ActivationExpiresAt).Round(time.Hour) != 30*24*time.Hour {
		t.Fatalf("%+v, %v", batch, err)
	}
	if _, err := db.Exec(`UPDATE hotspot_vouchers SET activation_expires_at = now() - interval '1 second' WHERE code = $1`, issued[0].Code); err != nil {
		t.Fatal(err)
	}
	if got, err := getVoucherBatch(db, batch.ID); err != nil || got.ActiveCount != 2 || got.ExpiredCount != 1 || got.ProfileName != "Emissão crédito" || got.Note != "revenda" || *got.SubscriptionDurationValue != 7 || got.SubscriptionDurationUnit != "week" {
		t.Fatalf("%+v, %v", got, err)
	}
	for status, want := range map[string]int{"expired": 1, "active": 2, "": 3, "redeemed": 0} {
		if list, err := listVouchers(db, status, batch.ID); err != nil || len(list) != want || (want > 0 && list[0].ProfileID != credit) {
			t.Fatalf("%q: %+v, %v", status, list, err)
		}
	}
	if err := profilestore.DeleteProfile(db, credit); !errors.Is(err, profilestore.ErrInUse) {
		t.Fatal(err)
	}
	if err := profilestore.DeleteProfile(db, free); err != nil {
		t.Fatal(err)
	}
}
