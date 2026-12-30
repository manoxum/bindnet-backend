package settings

import (
	"context"
	"database/sql"
	"fmt"

	"bindnet/backend/internal/strength"
)

// weakWifi recusa uma senha NOVA e fraca: o painel envia sempre a configuração toda, e a que já
// está gravada não pode impedir de a gravar.
func weakWifi(ctx context.Context, db *sql.DB, clean map[string]string) error {
	password, sent := clean["WIFI_PASSWORD"]
	if !sent || password == "" || clean["WIFI_OPEN"] == "true" || Wired(clean) {
		return nil
	}
	current, err := Get(ctx, db)
	if err != nil {
		return err
	}
	if password == current["WIFI_PASSWORD"] {
		return nil
	}
	if err := strength.Password(password); err != nil {
		return fmt.Errorf("senha do Wi-Fi: %w", err)
	}
	return nil
}
