package subscriptionstore

import (
	"testing"
	"time"
)

func at(value string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", value)
	if err != nil {
		panic(err)
	}
	return t
}

func TestMonthEndIsKept(t *testing.T) {
	for _, c := range []struct {
		from  string
		value int
		unit  string
		want  string
	}{
		{"2027-01-31 10:00", 1, "month", "2027-02-28 10:00"},
		{"2028-01-31 10:00", 1, "month", "2028-02-29 10:00"},
		{"2027-08-31 10:00", 1, "month", "2027-09-30 10:00"},
		{"2027-11-30 23:59", 3, "month", "2028-02-29 23:59"},
		{"2027-12-15 00:00", 1, "month", "2028-01-15 00:00"},
		{"2027-12-31 23:30", 1, "hour", "2028-01-01 00:30"},
		{"2027-02-28 12:00", 7, "day", "2027-03-07 12:00"},
		{"2027-02-28 12:00", 2, "week", "2027-03-14 12:00"},
	} {
		if got := (Duration{&c.value, c.unit}).Expiry(at(c.from)); !got.Equal(at(c.want)) {
			t.Errorf("%s + %d %s = %s, esperava %s", c.from, c.value, c.unit, got, c.want)
		}
	}
}

// Doze renovacoes de um mes valem o mesmo que um ano, sem dias perdidos em fevereiro.
func TestMonthlyRenewalsDoNotDrift(t *testing.T) {
	one := 1
	month := Duration{&one, "month"}
	end, anchor := month.from(at("2027-01-31 10:00"), 0)
	for range 11 {
		end, anchor = month.from(*end, anchor)
	}
	if !end.Equal(at("2028-01-31 10:00")) {
		t.Fatalf("depois de doze meses: %s", end)
	}
	end, anchor = Duration{&one, "day"}.from(at("2027-02-28 10:00"), 31)
	if !end.Equal(at("2027-03-01 10:00")) || anchor != 1 {
		t.Fatalf("um prazo em dias passa a contar do novo dia: %s, %d", end, anchor)
	}
}

func TestDurationLimits(t *testing.T) {
	zero, one, huge := 0, 1, 1000
	for _, d := range []Duration{{&zero, "day"}, {&one, "year"}, {&one, ""}, {&huge, "month"}} {
		if d.Valid() {
			t.Errorf("aceitou %v", d)
		}
	}
	if !(Duration{nil, "day"}).Valid() || (Duration{nil, "day"}).Expiry(time.Now()) != nil {
		t.Error("sem prazo tem de ser permitido")
	}
}
