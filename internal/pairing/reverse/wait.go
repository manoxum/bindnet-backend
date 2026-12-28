package reverse

import (
	"io"
	"sync"
	"time"
)

// Wait e o outro lado de Park: segura a ligacao viva ate ser precisa e devolve nil
// quando o outro no a quer usar. keep, antes de cada sinal, diz se ainda vale a pena.
func Wait(stream io.ReadWriteCloser, keep func() bool) error {
	var once sync.Once
	stop := make(chan struct{})
	defer once.Do(func() { close(stop) })
	var writing sync.WaitGroup
	writing.Go(func() {
		tick := time.NewTicker(Every)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
			if _, err := stream.Write([]byte{Alive}); err != nil || !keep() {
				stream.Close()
				return
			}
		}
	})
	one := make([]byte, 1)
	if _, err := io.ReadFull(stream, one); err != nil {
		return err
	}
	if one[0] != Go {
		return ErrNone
	}
	// Nenhum sinal de vida pode sair depois de Ready: ja seria conteudo.
	once.Do(func() { close(stop) })
	writing.Wait()
	_, err := stream.Write([]byte{Ready})
	return err
}
