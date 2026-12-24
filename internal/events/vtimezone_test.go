package events

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func encodeTZ(t *testing.T, tz *ical.Component) string {
	t.Helper()
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropProductID, "-//prueba//ES")
	cal.Children = append(cal.Children, tz)
	var b bytes.Buffer
	if err := ical.NewEncoder(&b).Encode(cal); err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(b.String(), "\r\n", "\n")
}

func TestVTimezone(t *testing.T) {
	cases := map[string][]string{
		"Europe/Madrid": {
			"BEGIN:DAYLIGHT\nDTSTART:19700329T020000\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0200\nTZNAME:CEST\nEND:DAYLIGHT",
			"BEGIN:STANDARD\nDTSTART:19701025T030000\nRRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU\nTZOFFSETFROM:+0200\nTZOFFSETTO:+0100\nTZNAME:CET\nEND:STANDARD",
		},
		"America/New_York": {
			"DTSTART:19700308T020000\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU\nTZOFFSETFROM:-0500\nTZOFFSETTO:-0400",
			"DTSTART:19701101T020000\nRRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU\nTZOFFSETFROM:-0400\nTZOFFSETTO:-0500",
		},
		"Australia/Sydney": {
			"BEGIN:STANDARD\nDTSTART:19700405T030000\nRRULE:FREQ=YEARLY;BYMONTH=4;BYDAY=1SU\nTZOFFSETFROM:+1100\nTZOFFSETTO:+1000",
			"BEGIN:DAYLIGHT\nDTSTART:19701004T020000\nRRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=1SU\nTZOFFSETFROM:+1000\nTZOFFSETTO:+1100",
		},
		"Asia/Tokyo":        {"BEGIN:STANDARD\nDTSTART:19700101T000000\nTZOFFSETFROM:+0900\nTZOFFSETTO:+0900\nTZNAME:JST\nEND:STANDARD"},
		"America/Sao_Paulo": {"DTSTART:19700101T000000\nTZOFFSETFROM:-0300\nTZOFFSETTO:-0300\nEND:STANDARD"},
		"Asia/Kolkata":      {"TZOFFSETFROM:+0530\nTZOFFSETTO:+0530"},
	}
	for name, wants := range cases {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		tz := VTimezone(name, loc, 2026)
		if tz == nil {
			t.Fatalf("%s: sin VTIMEZONE", name)
		}
		got := encodeTZ(t, tz)
		if !strings.Contains(got, "TZID:"+name+"\n") {
			t.Errorf("%s: falta TZID\n%s", name, got)
		}
		// El codificador ordena las propiedades: se compara cada componente
		// por sus líneas.
		for _, w := range wants {
			if !blockHas(got, strings.Split(w, "\n")) {
				t.Errorf("%s: falta\n%s\nen\n%s", name, w, got)
			}
		}
		if strings.Contains(got, "TZNAME:+") || strings.Contains(got, "TZNAME:-") {
			t.Errorf("%s: TZNAME numérico\n%s", name, got)
		}
	}
}

func TestEnsureTimezones(t *testing.T) {
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropProductID, "-//prueba//ES")
	ev := ical.NewComponent(ical.CompEvent)
	setMoment(ev, ical.PropDateTimeStart, time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC), false, "Europe/Madrid")
	setMoment(ev, ical.PropDateTimeEnd, time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC), false, "Europe/Madrid")
	ex := ical.NewProp(ical.PropExceptionDates)
	ex.Params.Set(ical.PropTimezoneID, "Zona/Inventada")
	ex.Value = "20261231T100000"
	ev.Props.Add(ex)
	cal.Children = append(cal.Children, ev)
	ensureTimezones(cal, 2026)
	ensureTimezones(cal, 2026) // no duplica
	n := 0
	for _, c := range cal.Children {
		if c.Name == ical.CompTimezone {
			n++
		}
	}
	if n != 1 || cal.Children[0].Name != ical.CompTimezone {
		t.Fatalf("%d VTIMEZONE, primero %s", n, cal.Children[0].Name)
	}
}

// blockHas indica si algún STANDARD o DAYLIGHT contiene todas las líneas.
func blockHas(text string, lines []string) bool {
	for _, kind := range []string{"STANDARD", "DAYLIGHT"} {
		for _, part := range strings.Split(text, "BEGIN:"+kind+"\n")[1:] {
			block := "BEGIN:" + kind + "\n" + part[:strings.Index(part, "END:"+kind)+len("END:"+kind)]
			ok := true
			for _, l := range lines {
				if !strings.Contains(block+"\n", l+"\n") {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
	}
	return false
}
