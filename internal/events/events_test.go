package events

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

var madrid = mustLoc("Europe/Madrid")

func mustLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

func parse(t *testing.T, body string) *ical.Calendar {
	t.Helper()
	body = strings.ReplaceAll(strings.TrimSpace(body), "\n", "\r\n") + "\r\n"
	cal, err := ical.NewDecoder(strings.NewReader(body)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func encode(t *testing.T, cal *ical.Calendar) string {
	t.Helper()
	var b bytes.Buffer
	if err := ical.NewEncoder(&b).Encode(cal); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func day(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, madrid)
	if err != nil {
		panic(err)
	}
	return t
}

func starts(evs []Event) []string {
	var out []string
	for _, e := range evs {
		out = append(out, e.Start)
	}
	return out
}

const weekly = `
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//prueba//ES
BEGIN:VEVENT
UID:serie-1
DTSTAMP:20260101T000000Z
DTSTART;TZID=Europe/Madrid:20260319T100000
DTEND;TZID=Europe/Madrid:20260319T110000
RRULE:FREQ=WEEKLY;COUNT=5
EXDATE;TZID=Europe/Madrid:20260402T100000
SUMMARY:Reunión
BEGIN:VALARM
ACTION:DISPLAY
TRIGGER:-PT15M
DESCRIPTION:Aviso
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:serie-1
DTSTAMP:20260101T000000Z
RECURRENCE-ID;TZID=Europe/Madrid:20260409T100000
DTSTART;TZID=Europe/Madrid:20260409T120000
DTEND;TZID=Europe/Madrid:20260409T130000
SUMMARY:Reunión movida
END:VEVENT
END:VCALENDAR`

func TestExpandWeeklyAcrossDST(t *testing.T) {
	cal := parse(t, weekly)
	evs, err := Expand("/c/a.ics", "/c/", cal, day("2026-03-01"), day("2026-05-01"), madrid)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(starts(evs), " ")
	// 19 y 26 de marzo (cambio de hora el 29), 2 de abril excluido, 9 movido a las 12, 16.
	want := "2026-03-19T10:00:00 2026-03-26T10:00:00 2026-04-09T12:00:00 2026-04-16T10:00:00"
	if got != want {
		t.Fatalf("ocurrencias\n got %s\nwant %s", got, want)
	}
	if evs[2].Title != "Reunión movida" || !evs[2].Override || evs[2].RecurrenceID != "20260409T080000Z" {
		t.Fatalf("excepción mal: %+v", evs[2])
	}
	if evs[0].End != "2026-03-19T11:00:00" || !evs[0].Recurring {
		t.Fatalf("primera ocurrencia mal: %+v", evs[0])
	}
}

func TestExpandOtherZoneShownInLocal(t *testing.T) {
	cal := parse(t, `
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//prueba//ES
BEGIN:VEVENT
UID:ny
DTSTAMP:20260101T000000Z
DTSTART;TZID=America/New_York:20260610T090000
DURATION:PT30M
SUMMARY:Llamada
END:VEVENT
END:VCALENDAR`)
	evs, err := Expand("/c/b.ics", "/c/", cal, day("2026-06-01"), day("2026-07-01"), madrid)
	if err != nil || len(evs) != 1 {
		t.Fatal(err, evs)
	}
	if evs[0].Start != "2026-06-10T15:00:00" || evs[0].End != "2026-06-10T15:30:00" {
		t.Fatalf("%+v", evs[0])
	}
}

func TestExpandAllDay(t *testing.T) {
	cal := parse(t, `
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//prueba//ES
BEGIN:VEVENT
UID:cumple
DTSTAMP:20260101T000000Z
DTSTART;VALUE=DATE:20200229
DTEND;VALUE=DATE:20200301
RRULE:FREQ=YEARLY
SUMMARY:Cumpleaños
END:VEVENT
END:VCALENDAR`)
	viaje := parse(t, `
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//prueba//ES
BEGIN:VEVENT
UID:viaje
DTSTAMP:20260101T000000Z
DTSTART;VALUE=DATE:20261230
DTEND;VALUE=DATE:20270102
SUMMARY:Viaje
END:VEVENT
END:VCALENDAR`)
	evs, err := Expand("/c/c.ics", "/c/", cal, day("2028-01-01"), day("2029-01-01"), madrid)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].Start != "2028-02-29" || evs[0].End != "2028-03-01" || !evs[0].AllDay {
		t.Fatalf("cumpleaños: %+v", evs)
	}
	// El viaje empieza antes del intervalo y termina dentro.
	evs, _ = Expand("/c/v.ics", "/c/", viaje, day("2027-01-01"), day("2027-02-01"), madrid)
	found := false
	for _, e := range evs {
		if e.Title == "Viaje" {
			found = e.Start == "2026-12-30" && e.End == "2027-01-02"
		}
	}
	if !found {
		t.Fatalf("viaje: %+v", evs)
	}
}

func TestUntilDateIsInclusive(t *testing.T) {
	cal := parse(t, `
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//prueba//ES
BEGIN:VEVENT
UID:u
DTSTAMP:20260101T000000Z
DTSTART;TZID=Europe/Madrid:20261201T180000
RRULE:FREQ=DAILY;UNTIL=20261203
SUMMARY:Curso
END:VEVENT
END:VCALENDAR`)
	evs, _ := Expand("/c/u.ics", "/c/", cal, day("2026-11-01"), day("2027-01-01"), madrid)
	if len(evs) != 3 {
		t.Fatalf("esperadas 3, hay %v", starts(evs))
	}
}

func TestOccurrenceEditCreatesOverride(t *testing.T) {
	cal := parse(t, weekly)
	now := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	err := ApplyEdit(cal, Edit{Href: "/c/a.ics", Scope: "occurrence", RecurrenceID: "20260326T090000Z",
		Title: "Reunión especial", Start: "2026-03-26T16:00:00", End: "2026-03-26T17:00:00"}, madrid, now)
	if err != nil {
		t.Fatal(err)
	}
	out := encode(t, cal)
	if !strings.Contains(out, "RECURRENCE-ID;TZID=Europe/Madrid:20260326T100000") {
		t.Fatalf("RECURRENCE-ID no coincide con DTSTART:\n%s", out)
	}
	if strings.Count(out, "BEGIN:VALARM") != 2 {
		t.Fatalf("la excepción debe conservar la alarma:\n%s", out)
	}
	evs, _ := Expand("/c/a.ics", "/c/", cal, day("2026-03-01"), day("2026-05-01"), madrid)
	if evs[1].Start != "2026-03-26T16:00:00" || evs[1].Title != "Reunión especial" {
		t.Fatalf("%+v", evs[1])
	}
	if len(evs) != 4 {
		t.Fatalf("no debe duplicar ocurrencias: %v", starts(evs))
	}
}

func TestDeleteOccurrence(t *testing.T) {
	cal := parse(t, weekly)
	now := time.Now()
	if err := DeleteOccurrence(cal, "20260409T080000Z", madrid, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteOccurrence(cal, "20260319T090000Z", madrid, now); err != nil {
		t.Fatal(err)
	}
	out := encode(t, cal)
	if strings.Contains(out, "Reunión movida") {
		t.Fatal("la excepción de la ocurrencia borrada debe desaparecer")
	}
	if !strings.Contains(out, "EXDATE;TZID=Europe/Madrid:20260319T100000") {
		t.Fatalf("EXDATE con el formato de DTSTART:\n%s", out)
	}
	evs, _ := Expand("/c/a.ics", "/c/", cal, day("2026-03-01"), day("2026-05-01"), madrid)
	if got := strings.Join(starts(evs), " "); got != "2026-03-26T10:00:00 2026-04-16T10:00:00" {
		t.Fatal(got)
	}
}

func TestSeriesShiftFromOccurrence(t *testing.T) {
	cal := parse(t, weekly)
	err := ApplyEdit(cal, Edit{Href: "/c/a.ics", Scope: "series", OccurrenceStart: "2026-03-26T10:00:00",
		Title: "Reunión", Start: "2026-03-26T11:00:00", End: "2026-03-26T12:30:00", RRule: "FREQ=WEEKLY;COUNT=5"}, madrid, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out := encode(t, cal)
	for _, want := range []string{
		"DTSTART;TZID=Europe/Madrid:20260319T110000",
		"DTEND;TZID=Europe/Madrid:20260319T123000",
		"EXDATE;TZID=Europe/Madrid:20260402T110000",
		"RECURRENCE-ID;TZID=Europe/Madrid:20260409T110000",
		"SEQUENCE:1",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("falta %s:\n%s", want, out)
		}
	}
	evs, _ := Expand("/c/a.ics", "/c/", cal, day("2026-03-01"), day("2026-05-01"), madrid)
	if got := strings.Join(starts(evs), " "); got != "2026-03-19T11:00:00 2026-03-26T11:00:00 2026-04-09T12:00:00 2026-04-16T11:00:00" {
		t.Fatal(got)
	}
}

func TestRemovingRepeatDropsExceptions(t *testing.T) {
	cal := parse(t, weekly)
	err := ApplyEdit(cal, Edit{Href: "/c/a.ics", Title: "Reunión única",
		Start: "2026-03-19T10:00:00", End: "2026-03-19T11:00:00"}, madrid, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out := encode(t, cal)
	if strings.Contains(out, "RRULE") || strings.Contains(out, "EXDATE") || strings.Contains(out, "RECURRENCE-ID") {
		t.Fatalf("quedan restos de la serie:\n%s", out)
	}
	if !strings.Contains(out, "DTSTART;TZID=Europe/Madrid:20260319T100000") {
		t.Fatalf("no debe reescribir fechas sin cambios:\n%s", out)
	}
}

func TestEditKeepsUnknownProperties(t *testing.T) {
	cal := parse(t, `
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//prueba//ES
BEGIN:VEVENT
UID:x
DTSTAMP:20260101T000000Z
DTSTART:20260610T070000Z
DTEND:20260610T080000Z
SUMMARY:Médico
ORGANIZER:mailto:organizador@example.com
ATTENDEE;CN=Persona:mailto:persona@example.com
X-OTRA-APP:valor
END:VEVENT
END:VCALENDAR`)
	err := ApplyEdit(cal, Edit{Href: "/c/x.ics", Title: "Médico", Location: "Consulta 3",
		Start: "2026-06-10T10:00:00", End: "2026-06-10T11:00:00"}, madrid, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out := encode(t, cal)
	for _, want := range []string{"ORGANIZER", "ATTENDEE", "X-OTRA-APP:valor", "LOCATION:Consulta 3", "DTSTART:20260610T080000Z"} {
		if !strings.Contains(out, want) {
			t.Fatalf("falta %s:\n%s", want, out)
		}
	}
}

func TestNewCalendar(t *testing.T) {
	cal, uid, err := NewCalendar(Edit{Calendar: "/c/", Title: "Cena", Start: "2026-12-24T21:00", RRule: "FREQ=YEARLY"}, madrid, time.Now())
	if err != nil || uid == "" {
		t.Fatal(err)
	}
	out := encode(t, cal)
	for _, want := range []string{"DTSTART;TZID=Europe/Madrid:20261224T210000", "DTEND;TZID=Europe/Madrid:20261224T220000", "RRULE:FREQ=YEARLY", "PRODID:" + prodID} {
		if !strings.Contains(out, want) {
			t.Fatalf("falta %s:\n%s", want, out)
		}
	}
	allDay, _, err := NewCalendar(Edit{Title: "Fiesta", AllDay: true, Start: "2026-12-25", End: "2026-12-25"}, madrid, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if out := encode(t, allDay); !strings.Contains(out, "DTSTART;VALUE=DATE:20261225") || !strings.Contains(out, "DTEND;VALUE=DATE:20261226") {
		t.Fatal(out)
	}
	if _, _, err := NewCalendar(Edit{Title: " ", Start: "2026-12-24T21:00"}, madrid, time.Now()); err == nil {
		t.Fatal("sin título debe fallar")
	}
	if _, _, err := NewCalendar(Edit{Title: "a", Start: "2026-12-24T21:00", RRule: "FREQ=NUNCA"}, madrid, time.Now()); err == nil {
		t.Fatal("RRULE inválida debe fallar")
	}
}

func TestOccurrenceLimit(t *testing.T) {
	cal := parse(t, `
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//prueba//ES
BEGIN:VEVENT
UID:m
DTSTAMP:20260101T000000Z
DTSTART:20000101T000000Z
DURATION:PT1M
RRULE:FREQ=MINUTELY
SUMMARY:Ruido
END:VEVENT
END:VCALENDAR`)
	evs, err := Expand("/c/m.ics", "/c/", cal, day("2026-06-01"), day("2026-06-08"), madrid)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) > MaxOccurrences+1 {
		t.Fatalf("demasiadas ocurrencias: %d", len(evs))
	}
}
