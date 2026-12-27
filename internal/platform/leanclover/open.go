// Package leanclover abre a CloverDB com o badger afinado para um registo
// pequeno. A CloverDB 1.2.0 usa as opcoes por omissao (memtables de 64 MB em
// memoria, cache de blocos de 256 MB) e nao deixa passar outras, por isso a
// base badger e aberta aqui e entregue ao motor dela.
package leanclover

import (
	"log"
	"reflect"
	"runtime/debug"
	"unsafe"

	badger "github.com/dgraph-io/badger/v3"
	"github.com/ostafen/clover"
)

// Open equivale a clover.Open, com menos memoria.
func Open(dir string) (*clover.DB, error) {
	return clover.Open(dir, func(config *clover.Config) error {
		config.Storage = &engine{config.Storage}
		return nil
	})
}

type engine struct{ clover.StorageEngine }

func (e *engine) Open(path string) error {
	field, ok := databaseField(e.StorageEngine)
	if !ok {
		log.Printf("[backend] CloverDB com estrutura inesperada; a abrir com as opcoes por omissao")
		return e.StorageEngine.Open(path)
	}
	if err := flushLargeLogs(path); err != nil {
		return err
	}
	db, err := badger.Open(options(path))
	if err != nil {
		return err
	}
	field.Set(reflect.ValueOf(db))
	return nil
}

// databaseField devolve o campo privado "db" do motor, ja com escrita.
func databaseField(inner clover.StorageEngine) (reflect.Value, bool) {
	value := reflect.ValueOf(inner)
	if value.Kind() != reflect.Pointer || value.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	field := value.Elem().FieldByName("db")
	if !field.IsValid() || field.Type() != reflect.TypeOf((*badger.DB)(nil)) {
		return reflect.Value{}, false
	}
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem(), true
}

// releaseMemory devolve ao sistema o que uma abertura grande usou.
func releaseMemory() { debug.FreeOSMemory() }
