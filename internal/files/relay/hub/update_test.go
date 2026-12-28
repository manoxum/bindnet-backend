package hub

import (
	"errors"
	"testing"
)

func TestRelayUpdateKeepsLinkAndAllowsEmptyFolder(t *testing.T) {
	h := newTestHub()
	s, err := h.Register("client-dddd", "p", "folder", []Entry{{Path: "p/a", Size: 1}})
	if err != nil {
		t.Fatal(err)
	}
	token, rev := s.Token, s.Rev
	next, err := h.Update("client-dddd", s.ID, []Entry{{Path: "p/a", Size: 2}, {Path: "p/b", Size: 3}})
	if err != nil || next.Token != token || next.Items != 2 || next.SizeBytes != 5 || next.Rev <= rev {
		t.Fatalf("atualizacao: %+v %v", next, err)
	}
	same, _ := h.Update("client-dddd", s.ID, []Entry{{Path: "p/b", Size: 3}, {Path: "p/a", Size: 2}})
	if same.Rev != next.Rev {
		t.Error("a mesma lista nao deve mudar a revisao")
	}
	if _, err := h.Pull(s.ID, Entry{Path: "p/a", Size: 1}, 0, 1); err == nil {
		t.Error("um tamanho antigo devia ser recusado")
	}
	empty, err := h.Update("client-dddd", s.ID, nil)
	if err != nil || empty.Items != 0 {
		t.Fatalf("pasta vazia: %v", err)
	}
	if _, ok := h.ByToken(token); !ok {
		t.Error("o link devia continuar valido")
	}
	if _, err := h.RegisterRestore("client-dddd", s.ID, token, "p", "folder", nil); err != nil {
		t.Errorf("retomar uma pasta vazia: %v", err)
	}
}

func TestRelayUpdateValidatesAndRequiresOwner(t *testing.T) {
	h := newTestHub()
	s, _ := h.Register("client-eeee", "p", "folder", []Entry{{Path: "p/a", Size: 1}})
	if _, err := h.Update("client-ffff", s.ID, nil); !errors.Is(err, ErrClaimed) {
		t.Errorf("outra aba: %v", err)
	}
	for _, p := range []string{"../x", "/etc/passwd", "", "a\x00b"} {
		if _, err := h.Update("client-eeee", s.ID, []Entry{{Path: p, Size: 1}}); err == nil {
			t.Errorf("caminho %q devia ser recusado", p)
		}
	}
	if _, err := h.Update("client-eeee", s.ID, make([]Entry, relayMaxEntries+1)); err == nil {
		t.Error("o limite de ficheiros devia valer")
	}
	f, _ := h.Register("client-eeee", "f", "file", []Entry{{Path: "f", Size: 1}})
	if _, err := h.Update("client-eeee", f.ID, nil); err == nil {
		t.Error("um ficheiro nao pode ficar sem entrada")
	}
	h.Remove(s.ID)
	if _, err := h.Update("client-eeee", s.ID, nil); !errors.Is(err, ErrGone) {
		t.Errorf("partilha retirada: %v", err)
	}
}

func TestRelayWatchAsksOwnerOnceInAWhile(t *testing.T) {
	h := newTestHub()
	s, _ := h.Register("client-gggg", "p", "folder", []Entry{{Path: "p/a", Size: 1}})
	ch, _ := h.Attach("client-gggg")
	h.Watch(s.ID)
	h.Watch(s.ID)
	if ev := <-ch; ev.Type != "rescan" || ev.Share != s.ID || len(ch) != 0 {
		t.Errorf("pedido inesperado: %+v, por ler %d", ev, len(ch))
	}
}

func TestRelayRefuseFailsFastAndLetsAnotherTabTakeOver(t *testing.T) {
	h := newTestHub()
	s, _ := h.Register("client-hhhh", "p", "folder", []Entry{{Path: "p/a", Size: 1}})
	ch, _ := h.Attach("client-hhhh")
	tr, err := h.Pull(s.ID, Entry{Path: "p/a", Size: 1}, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	<-ch
	if h.Refuse("client-iiii", s.ID, tr.id, true) {
		t.Error("so a dona pode recusar")
	}
	if !h.Refuse("client-hhhh", s.ID, tr.id, true) || h.Online(s.ID) {
		t.Error("a partilha devia ficar offline")
	}
	if _, err := h.Stream(t.Context(), tr, nil, nil); !errors.Is(err, ErrOffline) {
		t.Errorf("a descarga devia falhar logo: %v", err)
	}
	h.Attach("client-jjjj")
	if _, err := h.RegisterRestore("client-jjjj", s.ID, s.Token, "p", "folder", []Entry{{Path: "p/a", Size: 1}}); err != nil || !h.Online(s.ID) {
		t.Errorf("outra aba devia poder retomar: %v", err)
	}
}
