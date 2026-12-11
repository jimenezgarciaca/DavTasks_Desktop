package tasks

import (
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func todo(t *testing.T, extra string) *ical.Calendar {
	t.Helper()
	body := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:t1\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:Llamar\r\n" +
		strings.ReplaceAll(extra, "\n", "\r\n") + "END:VTODO\r\nEND:VCALENDAR\r\n"
	cal, err := ical.NewDecoder(strings.NewReader(body)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func TestTaskAlarms(t *testing.T) {
	from := time.Date(2026, 12, 11, 0, 0, 0, 0, madrid)
	to := from.Add(48 * time.Hour)
	// Con hora y sin VALARM: a la hora de vencimiento.
	a := Alarms("/l/t1.ics", todo(t, "DUE;TZID=Europe/Madrid:20261211T173000\n"), from, to, madrid)
	if len(a) != 1 || a[0].At.In(madrid).Format("15:04") != "17:30" || !strings.Contains(a[0].Body, "17:30") {
		t.Fatalf("%+v", a)
	}
	// Solo fecha y sin VALARM: ningún aviso (va en el resumen diario).
	if a := Alarms("/l/t1.ics", todo(t, "DUE;VALUE=DATE:20261211\n"), from, to, madrid); len(a) != 0 {
		t.Fatalf("%+v", a)
	}
	// VALARM relativo al vencimiento de una tarea con solo fecha: a las 9:00.
	a = Alarms("/l/t1.ics", todo(t, "DUE;VALUE=DATE:20261212\nBEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:x\nTRIGGER;RELATED=END:PT0S\nEND:VALARM\n"), from, to, madrid)
	if len(a) != 1 || a[0].At.In(madrid).Format("02 15:04") != "12 09:00" {
		t.Fatalf("%+v", a)
	}
	// Atendido en el móvil (LASTACK posterior): no avisa. Pospuesto: avisa a esa hora.
	a = Alarms("/l/t1.ics", todo(t, "DUE;TZID=Europe/Madrid:20261211T173000\nX-MOZ-LASTACK:20261211T163100Z\nX-MOZ-SNOOZE-TIME:20261211T180000Z\n"), from, to, madrid)
	if len(a) != 1 || a[0].At.In(madrid).Format("15:04") != "19:00" {
		t.Fatalf("%+v", a)
	}
	// Completada: nada.
	if a := Alarms("/l/t1.ics", todo(t, "DUE;TZID=Europe/Madrid:20261211T173000\nSTATUS:COMPLETED\nCOMPLETED:20261210T100000Z\n"), from, to, madrid); len(a) != 0 {
		t.Fatalf("%+v", a)
	}
}
