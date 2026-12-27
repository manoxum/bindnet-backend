package backup

import (
	"context"
	"log"
	"time"

	"bindnet/backend/internal/backup/settings"
)

// RunSchedule verifica a cada tick se o intervalo ja passou.
func (s *Service) RunSchedule(ctx context.Context, tick time.Duration) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.scheduleTick(ctx)
		}
	}
}

// scheduleTick faz a copia agendada, a menos que uma aplicacao integrada
// (KaxaFirme) ja esteja a fazer as copias. Se ela parar, o prazo passa e o
// agendamento volta sozinho.
func (s *Service) scheduleTick(ctx context.Context) {
	if s.handover.Suspended(ctx) {
		return
	}
	cfg, err := settings.Load(ctx, s.db)
	if err != nil || !cfg.ScheduleEnabled || cfg.Passphrase == "" {
		return
	}
	if cfg.LastRunAt != nil && time.Since(*cfg.LastRunAt) < time.Duration(cfg.IntervalHours)*time.Hour {
		return
	}
	if err := s.RunNow(ctx); err != nil {
		log.Printf("[backend] copia de seguranca agendada: %v", err)
	} else {
		log.Println("[backend] copia de seguranca agendada concluida")
	}
}
