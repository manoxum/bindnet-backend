package settings

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"strings"
)

// Alfabeto sem letras que se confundem ao copiar a mao (0/O, 1/I). Sao 32
// simbolos, por isso cada byte aleatorio da um simbolo sem desvio.
const (
	passphraseAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	passphraseGroups   = 6
	passphraseGroupLen = 5 // 6 x 5 x 5 bits = 150 bits
)

var (
	ErrNothingPending = errors.New("nao ha nenhuma frase-passe por confirmar")
	ErrWrongGroup     = errors.New("o ultimo grupo nao corresponde a frase-passe")
)

func generatePassphrase() (string, error) {
	raw := make([]byte, passphraseGroups*passphraseGroupLen)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	var out strings.Builder
	for i, b := range raw {
		if i > 0 && i%passphraseGroupLen == 0 {
			out.WriteByte('-')
		}
		out.WriteByte(passphraseAlphabet[int(b)%len(passphraseAlphabet)])
	}
	return out.String(), nil
}

// EnsurePassphrase gera e guarda uma frase-passe forte se ainda nao houver
// nenhuma, e deixa-a por confirmar. Nunca troca a que ja existe: as copias
// anteriores so abrem com ela. created diz se acabou de ser gerada.
func EnsurePassphrase(ctx context.Context, db *sql.DB) (created bool, err error) {
	var missing bool
	err = db.QueryRowContext(ctx, `SELECT passphrase = '' FROM backup_config WHERE id = 1`).Scan(&missing)
	if err == nil && !missing {
		return false, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	passphrase, err := generatePassphrase()
	if err != nil {
		return false, err
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO backup_config (id) VALUES (1) ON CONFLICT (id) DO NOTHING`); err != nil {
		return false, err
	}
	// A condicao volta a ser verificada na escrita: dois pedidos ao mesmo tempo
	// nao podem trocar a frase-passe um do outro.
	result, err := db.ExecContext(ctx, `UPDATE backup_config SET passphrase = $1, passphrase_pending = true WHERE id = 1 AND passphrase = ''`, passphrase)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// PendingPassphrase devolve a frase-passe gerada, so enquanto a pessoa nao
// confirmar que a guardou. Depois disso nao volta a sair do servidor.
func PendingPassphrase(ctx context.Context, db *sql.DB) (string, error) {
	cfg, err := Load(ctx, db)
	if err != nil {
		return "", err
	}
	if !cfg.PassphrasePending || cfg.Passphrase == "" {
		return "", ErrNothingPending
	}
	return cfg.Passphrase, nil
}

// ConfirmPassphrase aceita a confirmacao quando a pessoa repete o ultimo grupo,
// lido do sitio onde a guardou.
func ConfirmPassphrase(ctx context.Context, db *sql.DB, lastGroup string) error {
	passphrase, err := PendingPassphrase(ctx, db)
	if err != nil {
		return err
	}
	want := passphrase[strings.LastIndexByte(passphrase, '-')+1:]
	got := strings.ToUpper(strings.TrimSpace(lastGroup))
	if subtle.ConstantTimeCompare([]byte(want), []byte(got)) != 1 {
		return ErrWrongGroup
	}
	_, err = db.ExecContext(ctx, `UPDATE backup_config SET passphrase_pending = false WHERE id = 1 AND passphrase = $1`, passphrase)
	return err
}
