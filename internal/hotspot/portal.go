package hotspot

import (
	"database/sql"
	"errors"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/hotspot/portal"
	"bindnet/backend/internal/hotspot/vouchers"
	"bindnet/backend/internal/hotspot/vouchers/redemption"
	"bindnet/backend/internal/workerapi"
)

// Portal da ao telemovel emparelhado o mesmo portal do cliente do hotspot.
type Portal = portal.Portal

// PortalOverview junta o estado, o historico e as mensagens de um dispositivo.
type PortalOverview = portal.Overview

// VoucherConflict: o voucher troca o perfil e falta a pessoa confirmar.
type VoucherConflict = redemption.Conflict

// VoucherRefusal traduz a recusa de um voucher para quem o tentou usar;
// refused=false: foi uma falha nossa.
func VoucherRefusal(err error) (message string, refused bool) {
	switch {
	case errors.Is(err, vouchers.ErrTooManyGuesses):
		return "muitas tentativas erradas: aguarde dez minutos", true
	case errors.Is(err, vouchers.ErrInvalid):
		return "este voucher não existe, já foi usado ou passou da validade", true
	case errors.Is(err, vouchers.ErrNotSpent):
		return err.Error(), true
	}
	return "", false
}

// NewPortal cria o portal usado por internal/mobileportal.
func NewPortal(db *sql.DB, worker *workerapi.Client, audit *audit.Client) *Portal {
	return portal.New(db, worker, audit)
}
