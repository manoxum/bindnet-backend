package testboard

import (
	"testing"
	"testing/fstest"
)

// O catalogo e editado a mao: este teste apanha um ficheiro partido antes de instalar.
func TestEmbeddedCatalogIsValid(t *testing.T) {
	areas, err := loadCatalog(catalogFiles)
	if err != nil || len(areas) == 0 {
		t.Fatalf("catalogo invalido: %v (%d areas)", err, len(areas))
	}
}

func TestCatalogRefusesMistakes(t *testing.T) {
	ok := `{"id":"a","title":"t","status":"done","howTo":"h"}`
	for name, items := range map[string]string{
		"id repetido":         ok + "," + ok,
		"estado desconhecido": `{"id":"a","title":"t","status":"feito","howTo":"h"}`,
		"sem modo de testar":  `{"id":"a","title":"t","status":"done"}`,
		"semente sem data":    `{"id":"a","title":"t","status":"done","howTo":"h","seed":[{"result":"works"}]}`,
	} {
		source := fstest.MapFS{"catalog/x.json": {Data: []byte(`{"area":"X","items":[` + items + `]}`)}}
		if _, err := loadCatalog(source); err == nil {
			t.Errorf("%s: devia ser recusado", name)
		}
	}
}
