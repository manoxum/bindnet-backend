package handover

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"bindnet/backend/internal/backup/settings"
	"bindnet/backend/internal/notify"
)

// ErrBusy: ja ha uma copia ou um restauro em curso.
var ErrBusy = errors.New("ja ha uma copia ou um restauro em curso")

type (
	// Build exporta e cifra com a frase-passe guardada; devolve ErrBusy em vez
	// de esperar.
	Build func(ctx context.Context) (name string, data []byte, err error)
	// TokenCheck valida o Bearer da integracao e devolve o id do token.
	TokenCheck func(w http.ResponseWriter, r *http.Request, db *sql.DB) (string, bool)
	// Recorder grava na auditoria em nome de quem pediu.
	Recorder func(ctx context.Context, action, actor string, details map[string]any)
)

type Service struct {
	db    *sql.DB
	build Build
	now   func() time.Time
}

func NewService(db *sql.DB, build Build) *Service {
	return &Service{db: db, build: build, now: time.Now}
}

// EnsurePassphrase garante uma frase-passe quando ha uma aplicacao com
// permissao de copia, e pede a pessoa que a guarde. O aviso nunca a leva.
func (s *Service) EnsurePassphrase(ctx context.Context) error {
	created, err := settings.EnsurePassphrase(ctx, s.db)
	if err != nil || !created {
		return err
	}
	log.Println("[backend] copias: frase-passe gerada, por confirmar no painel")
	notify.Publish(ctx, s.db, notify.KindSystem, "🔑 Guarde a frase-passe das cópias",
		"O Bindnet criou uma frase-passe para cifrar as cópias de segurança. Sem ela não é possível restaurar: guarde-a fora deste computador.", "/backups", true)
	return nil
}

// Suspended diz ao agendamento do Bindnet se deve ficar parado, porque a
// aplicacao esta a fazer as copias. Avisa uma vez quando ela falha o prazo. Na
// duvida (erro do banco) nao suspende: uma copia a mais nao faz mal.
func (s *Service) Suspended(ctx context.Context) bool {
	status, err := s.Status(ctx)
	if err != nil {
		log.Printf("[backend] copias: falha ao ver quem as faz: %v", err)
		return false
	}
	if status.Allowed {
		if err := s.EnsurePassphrase(ctx); err != nil {
			log.Printf("[backend] copias: falha ao preparar a frase-passe: %v", err)
		}
	}
	s.alert(ctx, status)
	return status.Active
}

func (s *Service) alert(ctx context.Context, status Status) {
	if !status.Overdue {
		_, _ = s.db.ExecContext(ctx, `UPDATE backup_config SET external_alerted_at = NULL WHERE id = 1 AND external_alerted_at IS NOT NULL`)
		return
	}
	result, err := s.db.ExecContext(ctx, `UPDATE backup_config SET external_alerted_at = $1 WHERE id = 1 AND external_alerted_at IS NULL`, s.now())
	if err != nil {
		return
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return
	}
	cfg, err := settings.Load(ctx, s.db)
	message := "O KaxaFirme não guardou nenhuma cópia do Bindnet dentro do prazo. As cópias automáticas do Bindnet voltaram a correr."
	if err != nil || !cfg.ScheduleEnabled {
		message = "O KaxaFirme não guardou nenhuma cópia do Bindnet dentro do prazo, e as cópias automáticas do Bindnet estão desligadas: neste momento ninguém as faz."
	}
	notify.Publish(ctx, s.db, notify.KindSystem, "⚠️ Cópias do Bindnet em falta", message, "/backups", true)
}
