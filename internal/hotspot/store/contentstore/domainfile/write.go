// Package domainfile grava o ficheiro compacto dos dominios de uma categoria de
// bloqueio. Quem o le e o dns-provider (bindnet-worker/dns, internal/blocklist):
// o formato muda nos dois lados ao mesmo tempo (ver docs/SoT/data.md).
//
// "BNBL\x02", sal de 16 bytes, bits do indice (1 byte), numero de entradas
// (uint32), indice de 2^bits+1 posicoes e as entradas (uint32), tudo big endian.
// Do SipHash-1-3 do dominio, com o sal por chave, os primeiros bits escolhem o balde e os 32
// seguintes ficam na entrada, por ordem dentro do balde.
package domainfile

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

const (
	magic     = "BNBL\x02"
	saltSize  = 16
	maxDomain = 253
	// partitions reparte os hashes por ficheiros de trabalho: so um de cada vez
	// fica na memoria para ordenar.
	partitions = 256
)

// newSalt e substituida nos testes, para o resultado ser sempre o mesmo.
var newSalt = func(salt []byte) error {
	_, err := rand.Read(salt)
	return err
}

type spill struct {
	files   [partitions]*os.File
	writers [partitions]*bufio.Writer
	salt    []byte
	count   uint64
}

// Write grava em path os dominios que feed entrega, sem os juntar em memoria, e
// troca o ficheiro por rename. Se algo falhar, fica o anterior. Devolve quantas
// entradas ficaram.
func Write(path string, feed func(add func(string) error) error) (int64, error) {
	work, err := os.MkdirTemp(filepath.Dir(path), ".build-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(work)
	salt, err := folderSalt(filepath.Dir(path))
	if err != nil {
		return 0, err
	}
	s := &spill{salt: salt}
	defer s.close()
	for i := range s.files {
		if s.files[i], err = os.Create(filepath.Join(work, fmt.Sprintf("%02x", i))); err != nil {
			return 0, err
		}
		s.writers[i] = bufio.NewWriterSize(s.files[i], 4096)
	}
	if err := feed(s.add); err != nil {
		return 0, err
	}
	return s.publish(path, work)
}

// folderSalt e o sal da pasta, criado na primeira gravacao. E o mesmo para todos
// os ficheiros: o leitor calcula assim um so hash por nome, seja qual for o
// numero de categorias.
func folderSalt(dir string) ([]byte, error) {
	path := filepath.Join(dir, "salt")
	if salt, err := os.ReadFile(path); err == nil && len(salt) == saltSize {
		return salt, nil
	}
	salt := make([]byte, saltSize)
	if err := newSalt(salt); err != nil {
		return nil, err
	}
	return salt, os.WriteFile(path, salt, 0o600)
}

func (s *spill) add(domain string) error {
	if domain == "" || len(domain) > maxDomain {
		return nil // nao e um nome que o DNS possa perguntar
	}
	var sum [8]byte
	binary.BigEndian.PutUint64(sum[:], sum13(binary.LittleEndian.Uint64(s.salt), binary.LittleEndian.Uint64(s.salt[8:]), domain))
	s.count++
	_, err := s.writers[sum[0]].Write(sum[:])
	return err
}

// part devolve os hashes de uma particao.
func (s *spill) part(i int) ([]uint64, error) {
	if err := s.writers[i].Flush(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(s.files[i].Name())
	if err != nil {
		return nil, err
	}
	hashes := make([]uint64, len(data)/8)
	for j := range hashes {
		hashes[j] = binary.BigEndian.Uint64(data[j*8:])
	}
	return hashes, nil
}

func (s *spill) close() {
	for _, file := range s.files {
		if file != nil {
			_ = file.Close()
		}
	}
}
