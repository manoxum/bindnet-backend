package single

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func shown(f File) string {
	rec := httptest.NewRecorder()
	Serve(rec, f)
	return rec.Body.String()
}

// O nome vem de quem partilha: aparece no texto, nos atributos e no script.
func TestNameIsNeverMarkup(t *testing.T) {
	body := shown(File{Name: `"></script><img src=x onerror=alert(1)>.png`, Bytes: 10})
	if strings.Contains(body, "<img") || strings.Count(body, "</script>") != 1 {
		t.Fatal("o nome tem de vir escapado")
	}
}

// Um caracter que vira o texto ao contrario esconderia a extensao: «gpj.exe» lia-se «exe.jpg».
func TestDisguisedNameShowsItsRealOrder(t *testing.T) {
	if strings.Contains(shown(File{Name: "foto\u202egpj.exe", Bytes: 10}), "\u202e") {
		t.Fatal("o nome mostrado nao pode virar o texto")
	}
}

// Sem pre-visualizacao nao ha «Noutro separador», e um programa traz um aviso.
func TestWhatCannotBeShownSaysSo(t *testing.T) {
	if body := shown(File{Name: "Instalar.exe", Bytes: 10}); !strings.Contains(body, "É um programa") || strings.Contains(body, `id="tab"`) {
		t.Error("falta o aviso do programa")
	}
	if body := shown(File{Name: "Tudo.zip", Bytes: 10}); strings.Contains(body, "É um programa") || !strings.Contains(body, "Descarregue para o abrir") {
		t.Error("um arquivo nao e um programa")
	}
	if body := shown(File{Name: "Foto.jpg", Bytes: 10, Downloads: 2}); !strings.Contains(body, `id="tab"`) || !strings.Contains(body, "2 descargas") {
		t.Error("uma imagem abre-se noutro separador")
	}
}

func TestGoneSaysNothingAboutTheFile(t *testing.T) {
	rec := httptest.NewRecorder()
	ServeGone(rec)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "já não funciona") || strings.Contains(rec.Body.String(), "data-save href") {
		t.Fatal(rec.Code)
	}
}
