package events

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

const me = "yo@example.com"

func newWithGuests(t *testing.T, list ...Guest) *ical.Calendar {
	t.Helper()
	cal, _, err := NewCalendar(Edit{Title: "Reunión", Start: "2026-12-30T10:00", End: "2026-12-30T11:00", RRule: "FREQ=WEEKLY"}, time.UTC, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := setGuests(cal, list, me); err != nil {
		t.Fatal(err)
	}
	return cal
}

func encoded(t *testing.T, cal *ical.Calendar) string {
	t.Helper()
	var b bytes.Buffer
	if err := ical.NewEncoder(&b).Encode(cal); err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(b.String(), "\r\n ", "")
}

func TestSetGuestsWritesInvitation(t *testing.T) {
	out := encoded(t, newWithGuests(t, Guest{Email: "ana@example.com", Name: "Pérez, \"Ana\""}, Guest{Email: "ANA@example.com"}, Guest{Email: me}))
	for _, want := range []string{"ORGANIZER:mailto:" + me, `CN="Pérez, Ana"`, "PARTSTAT=NEEDS-ACTION", "RSVP=TRUE", ":mailto:ana@example.com"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "ATTENDEE"); n != 1 {
		t.Errorf("%d asistentes, se esperaba 1", n)
	}
}

func TestSetGuestsKeepsAnswerAndCoversOverrides(t *testing.T) {
	cal := newWithGuests(t, Guest{Email: "ana@example.com"})
	p := cal.Children[0].Props.Get(ical.PropAttendee)
	p.Params.Set(ical.ParamParticipationStatus, "ACCEPTED")
	p.Params.Set("X-OTRO", "1")
	err := ApplyEdit(cal, Edit{Scope: "occurrence", RecurrenceID: "20270106T100000Z", Title: "Otra", Start: "2027-01-06T12:00", End: "2027-01-06T13:00"}, time.UTC, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := setGuests(cal, []Guest{{Email: "ana@example.com"}, {Email: "luis@example.com"}}, me); err != nil {
		t.Fatal(err)
	}
	if len(cal.Children) != 2 {
		t.Fatalf("%d componentes", len(cal.Children))
	}
	for _, c := range cal.Children {
		g := guests(c)
		if len(g) != 2 || g[0].Status != "accepted" || g[1].Status != "" {
			t.Errorf("invitados: %+v", g)
		}
	}
	if !strings.Contains(encoded(t, cal), "X-OTRO=1") {
		t.Error("se han perdido parámetros de otra app")
	}
	if err := setGuests(cal, nil, me); err != nil {
		t.Fatal(err)
	}
	if out := encoded(t, cal); strings.Contains(out, "ATTENDEE") || strings.Contains(out, "ORGANIZER") {
		t.Error("quedan invitados u organizador")
	}
}

func TestSetGuestsRejects(t *testing.T) {
	cal := newWithGuests(t)
	for _, bad := range []string{"", "ana", "Ana <ana@example.com>", "ana@example.com\r\nX:1"} {
		if err := setGuests(cal, []Guest{{Email: bad}}, me); err == nil {
			t.Errorf("%q aceptado", bad)
		}
	}
	if err := setGuests(cal, []Guest{{Email: "ana@example.com"}}, ""); err == nil {
		t.Error("sin correo propio no se puede invitar")
	}
}

func TestInvited(t *testing.T) {
	cal := newWithGuests(t, Guest{Email: "ana@example.com"})
	if invited(cal, "YO@example.com") {
		t.Error("el evento es propio")
	}
	if !invited(cal, "ana@example.com") || !invited(cal, "") {
		t.Error("el evento es de otra persona")
	}
	solo := newWithGuests(t)
	solo.Children[0].Props.Set(&ical.Prop{Name: ical.PropOrganizer, Params: ical.Params{}, Value: "mailto:ana@example.com"})
	if invited(solo, me) {
		t.Error("sin asistentes el evento se puede cambiar")
	}
	if invited(newWithGuests(t), "") {
		t.Error("sin organizador el evento es propio")
	}
}

func TestServiceGuestRules(t *testing.T) {
	cal := newWithGuests(t, Guest{Email: "ana@example.com"})
	s := NewService(nil, func() *time.Location { return time.UTC })
	s.items["/c/a.ics"] = &item{calendar: "/c/"}
	s.items["/c/a.ics"].obj.Cal = cal
	e := Edit{Href: "/c/a.ics", Calendar: "/otro/", Title: "Reunión", Start: "2026-12-30T10:00", End: "2026-12-30T11:00", RRule: "FREQ=WEEKLY"}
	s.SetAddress("otra@example.com")
	if err := s.Save(context.Background(), e); !errors.Is(err, ErrInvited) {
		t.Errorf("evento ajeno: %v", err)
	}
	s.SetAddress(me)
	if err := s.Save(context.Background(), e); err == nil || !strings.Contains(err.Error(), "calendario") {
		t.Errorf("cambio de calendario con invitados: %v", err)
	}
}
