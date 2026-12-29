// Package strength recusa senhas e PIN fáceis de adivinhar. Vale só ao defini-los: o que já
// estava gravado continua a entrar. As mesmas regras estão no celular (Strength.kt).
package strength

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

const (
	MinPassword = 10
	MaxPassword = 128
	MinPIN      = 6
	MaxPIN      = 12
)

var commonPINs = []string{"112233", "445566", "159753", "147258", "258369", "102030", "010203",
	"123321", "111222", "121314", "789456", "159357", "142536", "123654", "520520", "666888"}

var commonWords = []string{"password", "passw0rd", "p@ssw0rd", "senha", "senhasenha", "bindnet", "admin",
	"administrador", "qwerty", "qwertyuiop", "welcome", "benvindo", "bemvindo", "letmein", "iloveyou",
	"changeme", "trocar", "secreto", "secret", "futebol", "benfica", "sporting", "computador", "internet"}

var rows = []string{"abcdefghijklmnopqrstuvwxyz", "01234567890123456789", "qwertyuiopasdfghjklzxcvbnm", "1qaz2wsx3edc4rfv5tgb"}

// PIN diz porque este PIN é fraco; nil se serve.
func PIN(pin string) error {
	if len(pin) < MinPIN || len(pin) > MaxPIN || strings.Trim(pin, "0123456789") != "" {
		return errors.New("o PIN tem de ter 6 a 12 algarismos")
	}
	if distinct(pin) < 3 || repeated(pin) || run(pin) || slices.Contains(commonPINs, pin) {
		return errors.New("esse PIN é fácil de adivinhar: evite sequências e repetições")
	}
	return nil
}

// Password diz porque esta senha é fraca; nil se serve.
func Password(password string) error {
	size := len([]rune(password))
	if size < MinPassword || size > MaxPassword {
		return errors.New("a senha precisa de 10 a 128 caracteres")
	}
	lower := strings.ToLower(password)
	word := strings.TrimFunc(lower, func(r rune) bool { return !unicode.IsLetter(r) })
	if distinct(lower) < 5 || repeated(lower) || run(lower) || slices.Contains(commonWords, word) || slices.Contains(commonWords, lower) {
		return errors.New("essa senha é fácil de adivinhar: evite palavras comuns, sequências e repetições")
	}
	if size < 16 && classes(password) < 2 {
		return errors.New("junte letras com algarismos ou símbolos, ou use 16 caracteres ou mais")
	}
	return nil
}

func distinct(text string) int {
	seen := map[rune]bool{}
	for _, r := range text {
		seen[r] = true
	}
	return len(seen)
}

// repeated: o texto é um bocado repetido (121212, abcabcabc).
func repeated(text string) bool {
	return strings.Index((text + text)[1:], text)+1 < len(text)
}

// run: o texto todo segue uma fila do teclado, do alfabeto ou dos números, num ou noutro sentido.
func run(text string) bool {
	back := []rune(text)
	slices.Reverse(back)
	return slices.ContainsFunc(rows, func(row string) bool {
		return strings.Contains(row, text) || strings.Contains(row, string(back))
	})
}

func classes(text string) int {
	var found [4]bool
	for _, r := range text {
		switch {
		case unicode.IsLower(r):
			found[0] = true
		case unicode.IsUpper(r):
			found[1] = true
		case unicode.IsDigit(r):
			found[2] = true
		default:
			found[3] = true
		}
	}
	count := 0
	for _, one := range found {
		if one {
			count++
		}
	}
	return count
}
