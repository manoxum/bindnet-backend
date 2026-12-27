package main

import (
	"os"
	"runtime/debug"
)

// Quase toda a memoria viva sao os blocos da CloverDB, sem ponteiros: recolher
// com um quarto de folga (e nao o dobro) custa pouco e poupa cerca de 20 MB
// com o painel aberto. GOGC no ambiente continua a mandar.
func init() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(25)
	}
}
