package events

import (
	"testing"
	"time"
)

func TestEventAlarmsPerOccurrence(t *testing.T) {
	cal := parse(t, weekly) // VALARM -PT15M en la serie; la excepción del 9 de abril no lleva alarma
	from := time.Date(2026, 3, 25, 0, 0, 0, 0, madrid)
	to := time.Date(2026, 4, 17, 0, 0, 0, 0, madrid)
	a := Alarms("/c/a.ics", cal, from, to, madrid)
	var got []string
	for _, x := range a {
		got = append(got, x.At.In(madrid).Format("01-02 15:04"))
	}
	// 26/3 y 16/4 a las 9:45 (2/4 excluido, 9/4 es excepción sin alarma).
	if len(got) != 2 || got[0] != "03-26 09:45" || got[1] != "04-16 09:45" {
		t.Fatalf("%v", got)
	}
	if a[0].Title != "Reunión" || a[0].Key == a[1].Key {
		t.Fatalf("%+v", a)
	}
}
