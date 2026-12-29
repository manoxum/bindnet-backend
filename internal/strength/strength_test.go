package strength

import "testing"

func TestWeakOnesAreRefused(t *testing.T) {
	for _, pin := range []string{"1234", "123456", "654321", "000000", "121212", "123123", "112233", "90123456", "12ab56"} {
		if PIN(pin) == nil {
			t.Errorf("PIN %q passou", pin)
		}
	}
	for _, password := range []string{"curta1!", "password123", "Senha12345!", "aaaaaaaaaaaa", "abcabcabcabc", "qwertyuiop", "9876543210", "somenteletras", "1111122222"} {
		if Password(password) == nil {
			t.Errorf("senha %q passou", password)
		}
	}
}

func TestStrongOnesPass(t *testing.T) {
	if err := PIN("804917"); err != nil {
		t.Error(err)
	}
	for _, password := range []string{"Mangueira-72", "cavalo bateria agrafo certo", "v7Lk!q9Tz2"} {
		if err := Password(password); err != nil {
			t.Errorf("%q: %v", password, err)
		}
	}
}
