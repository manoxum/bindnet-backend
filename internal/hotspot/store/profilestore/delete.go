package profilestore

import (
	"database/sql"
	"errors"

	"bindnet/backend/internal/hotspot/store/commstore"
)

// ErrIsDefault e devolvido por DeleteProfile quando o
// alvo e o perfil "Padrao" semeado pela migration - protegido a nivel
// de app (nao ha CHECK no banco que impeca deletar a linha is_default,
// so o indice unico que garante no maximo um is_default=true).
var ErrIsDefault = errors.New("o perfil padrao nao pode ser removido")

// ErrInUse: apagar o perfil tirava a alguem o que ja comprou.
var ErrInUse = errors.New("o perfil tem vouchers por usar ou subscrições ativas: anule os vouchers ou mude o perfil desses dispositivos primeiro")

// DeleteProfile reatribui todo dispositivo vinculado ao perfil Padrao
// antes de apagar - nunca deixa hotspot_device_info.profile_id
// apontando para um perfil que nao existe mais.
func DeleteProfile(db *sql.DB, id string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// O trinco espera por uma emissao ou um resgate deste perfil a meio.
	var isDefault bool
	if err := tx.QueryRow(`SELECT is_default FROM hotspot_profiles WHERE id = $1 FOR UPDATE`, id).Scan(&isDefault); err == sql.ErrNoRows {
		return nil
	} else if err != nil {
		return err
	}
	if isDefault {
		return ErrIsDefault
	}
	var sold bool
	if err := tx.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM hotspot_vouchers WHERE profile_id = $1 AND status = 'active'
		                 AND (activation_expires_at IS NULL OR activation_expires_at > CURRENT_TIMESTAMP))
		    OR EXISTS (SELECT 1 FROM hotspot_device_subscriptions WHERE profile_id = $1 AND status = 'active')
	`, id).Scan(&sold); err != nil {
		return err
	}
	if sold {
		return ErrInUse
	}

	if _, err := tx.Exec(`UPDATE hotspot_device_info SET profile_id = $1 WHERE profile_id = $2`, DefaultProfileID, id); err != nil {
		return err
	}
	// Regras de comunicacao que referenciam o perfil sao removidas na
	// mesma transacao (refs polimorficas, sem FK no banco - ver
	// store/commstore/rules.go): regra orfa apontando pra perfil apagado
	// nunca deve sobrar avaliavel no motor de isolamento.
	if err := commstore.DeleteCommRulesForProfileTx(tx, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM hotspot_profiles WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit()
}
