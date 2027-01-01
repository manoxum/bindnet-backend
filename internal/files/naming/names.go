package naming

import (
	"fmt"
	"mime"
	"path/filepath"
	"strings"
)

func HumanSize(n int64) string {
	units := []string{"B", "KB", "MB", "GB"}
	f, i := float64(n), 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func ContentTypeOf(name string) string {
	if kind := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); kind != "" {
		return kind
	}
	return "application/octet-stream"
}

// CleanName tira caminhos e caracteres de controlo do nome enviado.
func CleanName(name string) string {
	name = filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '/' {
			return -1
		}
		return r
	}, name)
	if name == "." || name == ".." {
		return ""
	}
	if len(name) > 200 {
		name = name[len(name)-200:]
	}
	return name
}

// Visible tira os caracteres que mudam a direcao do texto: serviam para esconder
// a extensao de um programa.
func Visible(name string) string { return unturned(name, -1) }

// Shown e o Visible para um caminho ja conferido: troca em vez de tirar, senao
// «<invisivel>..» passava a «..» e saia da pasta ao descompactar.
func Shown(path string) string { return unturned(path, '_') }

func unturned(name string, to rune) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200e || r == 0x200f {
			return to
		}
		return r
	}, name)
}
