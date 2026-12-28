package nginxconf

import (
	"os"
	"path/filepath"
	"runtime"
)

// Enable liga o site name, ja em sites-available, em sites-enabled. A ligacao
// e relativa, para valer no backend e no nginx. No Windows criar ligacoes
// simbolicas exige privilegios que o servico nao tem: usa-se uma ligacao fixa,
// que acompanha o original enquanto este for reescrito no lugar.
func Enable(root, name string) error {
	link := filepath.Join(root, "sites-enabled", name)
	err := os.Symlink("../sites-available/"+name, link)
	if err != nil && runtime.GOOS == "windows" {
		return os.Link(filepath.Join(root, "sites-available", name), link)
	}
	return err
}
