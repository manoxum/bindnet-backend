package vouchers

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestGuessingVoucherCodesIsSlowedDown(t *testing.T) {
	guesses, now := &Guesses{}, time.Now()
	for i := 0; i < maxWrongPerDevice; i++ {
		if guesses.Blocked("aa:aa", now) {
			t.Fatalf("travou à tentativa %d: quem se engana a escrever tem de poder repetir", i+1)
		}
		guesses.Wrong("aa:aa", now)
	}
	if !guesses.Blocked("aa:aa", now) || guesses.Blocked("bb:bb", now) {
		t.Fatal("só o dispositivo que errou vezes demais fica à espera")
	}
	if guesses.Blocked("aa:aa", now.Add(guessWindow)) {
		t.Fatal("passado o prazo volta a poder tentar")
	}
	if !errors.Is(ErrTooManyGuesses, ErrInvalid) {
		t.Fatal("as rotas tratam-no como código inválido")
	}
}

// Trocar de endereco (e com isso de dispositivo) a cada tentativa nao contorna o limite.
func TestChangingDeviceDoesNotResetTheLimit(t *testing.T) {
	guesses, now := &Guesses{}, time.Now()
	for i := 0; i < maxWrongOverall; i++ {
		guesses.Wrong(fmt.Sprint("mac-", i), now)
	}
	if !guesses.Blocked("novo", now) {
		t.Fatal("quarenta códigos errados seguidos deviam travar toda a gente por uns minutos")
	}
	guesses.Wrong("mais-um", now.Add(guessWindow))
	if len(guesses.byDevice) != 1 || guesses.Blocked("novo", now.Add(guessWindow)) {
		t.Fatalf("as contagens antigas deviam sair: %d", len(guesses.byDevice))
	}
}
