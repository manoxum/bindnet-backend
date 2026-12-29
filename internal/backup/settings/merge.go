package settings

import (
	"errors"
	"net/url"
	"strings"

	"bindnet/backend/internal/backup/archive"

	"bindnet/backend/internal/strength"
)

// Merge valida o pedido do painel e aplica-o sobre a configuracao atual.
func Merge(current Config, req PublicConfig) (Config, error) {
	next := current
	if req.IntervalHours < 1 || req.IntervalHours > 720 || req.KeepCount < 1 || req.KeepCount > 100 {
		return current, errors.New("intervalo entre 1 e 720 horas e retencao entre 1 e 100 copias")
	}
	next.ScheduleEnabled, next.IntervalHours, next.KeepCount, next.LocalEnabled = req.ScheduleEnabled, req.IntervalHours, req.KeepCount, req.LocalEnabled
	if req.Passphrase != "" {
		if len(req.Passphrase) < archive.MinPassphrase {
			return current, errors.New("a frase-passe precisa de pelo menos 12 caracteres")
		}
		if weak := strength.Password(req.Passphrase); weak != nil && len(req.Passphrase) <= strength.MaxPassword {
			return current, weak
		}
		// Escolhida pela pessoa: ela conhece-a, nao ha nada por confirmar.
		next.Passphrase, next.PassphrasePending = req.Passphrase, false
	}
	next.WebDAVURL, next.WebDAVUser = strings.TrimSpace(req.WebDAVURL), strings.TrimSpace(req.WebDAVUser)
	if next.WebDAVURL != "" {
		parsed, err := url.Parse(next.WebDAVURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return current, errors.New("URL WebDAV invalido (pasta de destino, ex.: https://nuvem/remote.php/dav/files/eu/bindnet/)")
		}
	}
	if req.WebDAVPassword != "" {
		next.WebDAVPassword = req.WebDAVPassword
	}
	if strings.TrimSpace(req.GDriveClientID) != next.GDriveClientID {
		next.GDriveClientID = strings.TrimSpace(req.GDriveClientID)
		next.GDriveRefreshToken, next.GDriveAccount = "", ""
	}
	if req.GDriveClientSecret != "" {
		next.GDriveClientSecret = strings.TrimSpace(req.GDriveClientSecret)
	}
	if req.DisconnectGDrive {
		next.GDriveRefreshToken, next.GDriveAccount = "", ""
	}
	if next.ScheduleEnabled && next.Passphrase == "" {
		return current, errors.New("defina a frase-passe antes de ligar as copias automaticas")
	}
	return next, nil
}
