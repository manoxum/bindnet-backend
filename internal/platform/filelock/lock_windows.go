// Package filelock tranca um ficheiro entre processos.
package filelock

import (
	"os"

	"golang.org/x/sys/windows"
)

// Lock espera pela posse de file; a funcao devolvida larga-a.
func Lock(file *os.File) func() {
	handle := windows.Handle(file.Fd())
	area := &windows.Overlapped{}
	_ = windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, area)
	return func() { _ = windows.UnlockFileEx(handle, 0, 1, 0, area) }
}
