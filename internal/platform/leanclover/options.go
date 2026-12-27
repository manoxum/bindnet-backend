package leanclover

import (
	"os"
	"path/filepath"

	badger "github.com/dgraph-io/badger/v3"
)

// memTableSize limita cada transacao a 15% dele (perto de 14 mil registos):
// apagar muitos tem de ser feito por partes.
const memTableSize = 8 << 20

func options(path string) badger.Options {
	return badger.DefaultOptions(path).
		WithLoggingLevel(badger.ERROR).
		WithMemTableSize(memTableSize).
		WithNumMemtables(2).
		WithBlockCacheSize(8 << 20).
		WithNumCompactors(2).
		WithNumGoroutines(2).
		WithValueLogFileSize(64 << 20).
		WithMetricsEnabled(false)
}

// flushLargeLogs trata um registo de escrita (.mem) deixado por uma abertura
// com memtables maiores, que nao cabe nas pequenas: abre uma vez com as
// opcoes por omissao e fecha, o que o passa para o disco.
func flushLargeLogs(path string) error {
	logs, err := filepath.Glob(filepath.Join(path, "*.mem"))
	if err != nil {
		return err
	}
	for _, name := range logs {
		info, err := os.Stat(name)
		if err != nil || info.Size() <= 2*memTableSize {
			continue
		}
		db, err := badger.Open(badger.DefaultOptions(path).WithLoggingLevel(badger.ERROR))
		if err != nil {
			return err
		}
		if err := db.Close(); err != nil {
			return err
		}
		releaseMemory()
		break
	}
	return nil
}
