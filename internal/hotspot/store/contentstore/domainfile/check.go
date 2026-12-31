package domainfile

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

var errBadFile = errors.New("ficheiro de dominios danificado")

// Check valida o que o dns-provider exige para carregar o ficheiro: cabecalho,
// tamanho e indice. Uma lista sem entradas tambem nao serve.
func Check(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(file, header); err != nil || string(header[:len(magic)]) != magic {
		return errBadFile
	}
	indexBits := int(header[len(magic)+saltSize])
	count := binary.BigEndian.Uint32(header[headerSize-4:])
	if indexBits > maxBits || count == 0 ||
		info.Size() != int64(headerSize)+4*(int64(1)<<indexBits+1)+4*int64(count) {
		return errBadFile
	}
	reader, previous := bufio.NewReader(file), uint32(0)
	var buffer [4]byte
	for i := range 1<<indexBits + 1 {
		if _, err := io.ReadFull(reader, buffer[:]); err != nil {
			return errBadFile
		}
		position := binary.BigEndian.Uint32(buffer[:])
		if position < previous || (i == 0 && position != 0) {
			return errBadFile
		}
		previous = position
	}
	if previous != count {
		return errBadFile
	}
	return nil
}
