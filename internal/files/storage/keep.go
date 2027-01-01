package storage

import "context"

// Keeper recebe o que passou, para a copia temporaria (tracecopies.Service).
type Keeper interface {
	Keep(ctx context.Context, bucket, key, name string, size int64, direction string)
	Enabled() bool
}

// SetKeeper liga a copia temporaria (feito no arranque).
func (s *Service) SetKeeper(k Keeper) { s.keeper = k }

// Keep entrega um objeto ja guardado; sem ninguem ligado nao faz nada.
func (s *Service) Keep(ctx context.Context, key, name string, size int64, direction string) {
	if s.keeper != nil {
		s.keeper.Keep(ctx, Bucket, key, name, size, direction)
	}
}

// KeepSent guarda a copia do que sai, descarregado ou so visto. O que e area de
// transferencia de um celular nunca se guarda.
func (s *Service) KeepSent(ctx context.Context, f File) {
	if s.keeper != nil && s.keeper.Enabled() && !s.isClipboard(ctx, f.ID) {
		s.Keep(ctx, f.ObjectKey, f.Name, f.SizeBytes, "out")
	}
}

// isClipboard: na duvida (base sem resposta) conta como texto copiado.
func (s *Service) isClipboard(ctx context.Context, id string) bool {
	if id == "" {
		return false
	}
	var found bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM phone_files_out WHERE file_id::text = $1 AND clipboard)`, id).Scan(&found)
	return err != nil || found
}
