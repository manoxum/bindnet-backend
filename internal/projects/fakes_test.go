package projects

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strings"
	"testing"

	"bindnet/backend/internal/nginxsites"
)

var serverName = regexp.MustCompile(`server_name\s+([^;]+);`)

// fakeEdge guarda os sites em memoria; refuse imita um nginx -t falhado.
type fakeEdge struct {
	files   map[string]string
	enabled map[string]bool
	refuse  bool
	saves   int
}

func (f *fakeEdge) List() ([]nginxsites.Site, error) {
	var sites []nginxsites.Site
	for name, content := range f.files {
		var names []string
		for _, match := range serverName.FindAllStringSubmatch(content, -1) {
			names = append(names, strings.Fields(match[1])...)
		}
		sites = append(sites, nginxsites.Site{Name: name, Enabled: f.enabled[name], ServerNames: names})
	}
	return sites, nil
}

func (f *fakeEdge) Read(name string) (string, error) {
	if content, ok := f.files[name]; ok {
		return content, nil
	}
	return "", nginxsites.ErrNotFound
}

func (f *fakeEdge) Save(_ context.Context, name, content string, _ bool) error {
	if f.saves++; f.refuse {
		return errors.New("nginx -t falhou")
	}
	f.files[name], f.enabled[name] = content, true
	return nil
}

func (f *fakeEdge) SetEnabled(_ context.Context, name string, enabled bool) error {
	if _, ok := f.files[name]; !ok {
		return nginxsites.ErrNotFound
	}
	f.enabled[name] = enabled
	return nil
}

func (f *fakeEdge) Delete(_ context.Context, name string) error {
	delete(f.files, name)
	delete(f.enabled, name)
	return nil
}

func (f *fakeEdge) Reload(context.Context) error { return nil }

// beacon atende como o programa de computador, com o que se lhe mandar escrever.
func beacon(t *testing.T, says string) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Write([]byte(says))
			conn.Close()
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}
