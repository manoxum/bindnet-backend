package domainfile

import (
	"bufio"
	"encoding/binary"
	"io"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	headerSize = len(magic) + saltSize + 1 + 4
	maxBits    = 24
)

// publish junta as particoes, ja por ordem, no ficheiro final.
func (s *spill) publish(path, work string) (int64, error) {
	if s.count > math.MaxUint32 {
		return 0, os.ErrInvalid
	}
	out, err := os.Create(filepath.Join(work, "new"))
	if err != nil {
		return 0, err
	}
	defer out.Close()
	// cerca de 8 a 16 entradas por balde
	indexBits := min(bits.Len64(s.count>>4), maxBits)
	start := make([]uint32, 1<<indexBits+1)
	if _, err := out.Seek(int64(headerSize+4*len(start)), io.SeekStart); err != nil {
		return 0, err
	}
	total, err := s.entries(out, indexBits, start)
	if err != nil {
		return 0, err
	}
	for i := 1; i < len(start); i++ {
		start[i] += start[i-1]
	}
	header := append([]byte(magic), s.salt...)
	header = append(header, byte(indexBits))
	header = binary.BigEndian.AppendUint32(header, total)
	for _, position := range start {
		header = binary.BigEndian.AppendUint32(header, position)
	}
	if _, err := out.WriteAt(header, 0); err != nil {
		return 0, err
	}
	// Lista publica: o dns-provider, noutro contentor, so precisa de a ler.
	if err := out.Chmod(0o644); err != nil {
		return 0, err
	}
	if err := out.Sync(); err != nil {
		return 0, err
	}
	if err := out.Close(); err != nil {
		return 0, err
	}
	return int64(total), replace(out.Name(), path)
}

func (s *spill) entries(out io.Writer, indexBits int, start []uint32) (uint32, error) {
	writer := bufio.NewWriterSize(out, 64<<10)
	shift, take := uint(64-indexBits), uint(32-indexBits)
	var total uint32
	last := uint64(math.MaxUint64)
	for i := range partitions {
		hashes, err := s.part(i)
		if err != nil {
			return 0, err
		}
		slices.Sort(hashes)
		for _, hash := range hashes {
			bucket, entry := hash>>shift, uint32(hash>>take)
			key := bucket<<32 | uint64(entry)
			if key == last {
				continue
			}
			last = key
			var buffer [4]byte
			binary.BigEndian.PutUint32(buffer[:], entry)
			if _, err := writer.Write(buffer[:]); err != nil {
				return 0, err
			}
			start[bucket+1]++
			total++
		}
	}
	return total, writer.Flush()
}

// replace troca o ficheiro. No Windows falha enquanto o outro lado o le, o que
// dura uma fracao de segundo: tenta outra vez.
func replace(from, to string) (err error) {
	for range 20 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}
