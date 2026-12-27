package profilestore

import (
	"database/sql"
	"errors"

	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/pgerr"
)

// ErrNameTaken e devolvido por InsertProfile/UpdateProfile
// quando o nome ja esta em uso por outro perfil (violacao da constraint
// UNIQUE em hotspot_profiles.name) - o handler HTTP traduz isso pra 409.
var ErrNameTaken = errors.New("ja existe um perfil com esse nome")

func InsertProfile(db *sql.DB, req ProfileRequest) (Profile, error) {
	req.Limits = limitstore.NormalizeDeviceLimitUnits(req.Limits)
	profile, err := scanProfile(db.QueryRow(`
		INSERT INTO hotspot_profiles (
			name, download_rate_value, download_rate_unit, upload_rate_value, upload_rate_unit,
			limit_type, daily_quota_bytes, daily_quota_unit, weekly_quota_bytes, weekly_quota_unit,
			monthly_quota_bytes, monthly_quota_unit,
			credit_recharge_amount_bytes, credit_recharge_period, credit_plafond_bytes,
			time_mode, time_recharge_seconds, time_recharge_period, time_plafond_seconds, time_deadline_at,
			allow_internal_communication
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
		RETURNING `+profileColumns,
		req.Name, req.DownloadRateValue, req.DownloadRateUnit, req.UploadRateValue, req.UploadRateUnit,
		req.LimitType, req.DailyQuotaBytes, req.DailyQuotaUnit, req.WeeklyQuotaBytes, req.WeeklyQuotaUnit,
		req.MonthlyQuotaBytes, req.MonthlyQuotaUnit,
		req.CreditRechargeAmountBytes, req.CreditRechargePeriod, req.CreditPlafondBytes,
		req.TimeMode, req.TimeRechargeSeconds, req.TimeRechargePeriod, req.TimePlafondSeconds, req.TimeDeadlineAt,
		req.AllowInternalCommunication,
	))
	if pgerr.IsUniqueViolation(err) {
		return Profile{}, ErrNameTaken
	}
	return profile, err
}

func UpdateProfile(db *sql.DB, id string, req ProfileRequest) (Profile, bool, error) {
	req.Limits = limitstore.NormalizeDeviceLimitUnits(req.Limits)
	profile, err := scanProfile(db.QueryRow(`
		UPDATE hotspot_profiles
		SET name = $2, download_rate_value = $3, download_rate_unit = $4, upload_rate_value = $5, upload_rate_unit = $6,
		    limit_type = $7, daily_quota_bytes = $8, daily_quota_unit = $9, weekly_quota_bytes = $10, weekly_quota_unit = $11,
		    monthly_quota_bytes = $12, monthly_quota_unit = $13,
		    credit_recharge_amount_bytes = $14, credit_recharge_period = $15, credit_plafond_bytes = $16,
		    time_mode = $17, time_recharge_seconds = $18, time_recharge_period = $19, time_plafond_seconds = $20, time_deadline_at = $21,
		    allow_internal_communication = $22,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+profileColumns,
		id, req.Name, req.DownloadRateValue, req.DownloadRateUnit, req.UploadRateValue, req.UploadRateUnit,
		req.LimitType, req.DailyQuotaBytes, req.DailyQuotaUnit, req.WeeklyQuotaBytes, req.WeeklyQuotaUnit,
		req.MonthlyQuotaBytes, req.MonthlyQuotaUnit,
		req.CreditRechargeAmountBytes, req.CreditRechargePeriod, req.CreditPlafondBytes,
		req.TimeMode, req.TimeRechargeSeconds, req.TimeRechargePeriod, req.TimePlafondSeconds, req.TimeDeadlineAt,
		req.AllowInternalCommunication,
	))
	if pgerr.IsUniqueViolation(err) {
		return Profile{}, false, ErrNameTaken
	}
	if err == sql.ErrNoRows {
		return Profile{}, false, nil
	}
	if err != nil {
		return Profile{}, false, err
	}
	return profile, true, nil
}
