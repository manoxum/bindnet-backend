package relay

import (
	"strings"
	"testing"

	"bindnet/backend/internal/files/relay/hub"
)

// A lista muda, o link mantem-se e os ficheiros pedem-se pelo caminho.
func TestRelayFolderFollowsOwner(t *testing.T) {
	svc := newTestService()
	share, err := svc.relay.Register("client-live", "p", "folder", []hub.Entry{{Path: "p/b", Size: 4}})
	if err != nil {
		t.Fatal(err)
	}
	owner(t, svc, "client-live", map[int][]byte{0: []byte("novo!"), 1: []byte("bbbb")})
	srv := relayServer(svc)
	defer srv.Close()
	url := srv.URL + "/api/files/r/" + share.Token
	if _, err := svc.relay.Update("client-live", share.ID, []hub.Entry{{Path: "p/a", Size: 5}, {Path: "p/b", Size: 4}}); err != nil {
		t.Fatal(err)
	}
	if _, body := get(t, url+"?list=1", ""); !strings.Contains(string(body), `"p":"p/a"`) {
		t.Errorf("lista sem o ficheiro novo: %s", body)
	}
	if _, body := get(t, url+"?p=p%2Fb&download=1", ""); string(body) != "bbbb" {
		t.Errorf("pelo caminho veio %q", body)
	}
	if _, err := svc.relay.Update("client-live", share.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, body := get(t, url+"?list=1", ""); !strings.Contains(string(body), `"files":[]`) {
		t.Errorf("pasta vazia: %s", body)
	}
	if resp, _ := get(t, url+"?p=p%2Fb&download=1", ""); resp.StatusCode != 404 {
		t.Errorf("ficheiro removido: %d", resp.StatusCode)
	}
}
