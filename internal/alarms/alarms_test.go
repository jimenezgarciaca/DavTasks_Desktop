package alarms

import (
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func TestParseDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"-PT15M": -15 * time.Minute, "PT0S": 0, "P1D": 24 * time.Hour, "-P1DT2H": -26 * time.Hour,
		"P2W": 14 * 24 * time.Hour, "+PT1H30M": 90 * time.Minute,
	}
	for in, want := range cases {
		if got, err := ParseDuration(in); err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "P", "PT", "15M", "-P1X"} {
		if _, err := ParseDuration(bad); err == nil {
			t.Errorf("%q debe fallar", bad)
		}
	}
}

func TestTriggers(t *testing.T) {
	body := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:u\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20261212T090000Z\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nDESCRIPTION:a\r\nEND:VALARM\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER;RELATED=END:PT0S\r\nDESCRIPTION:b\r\nEND:VALARM\r\n" +
		"BEGIN:VALARM\r\nACTION:AUDIO\r\nTRIGGER;VALUE=DATE-TIME:20261211T200000Z\r\nEND:VALARM\r\n" +
		"BEGIN:VALARM\r\nACTION:EMAIL\r\nTRIGGER:-PT1H\r\nDESCRIPTION:c\r\nSUMMARY:c\r\nATTENDEE:mailto:a@example.com\r\nEND:VALARM\r\n" +
		"END:VEVENT\r\nEND:VCALENDAR\r\n"
	cal, err := ical.NewDecoder(strings.NewReader(body)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	ev := cal.Children[0]
	start := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	got := Triggers(ev, start, start.Add(time.Hour), time.UTC)
	want := []time.Time{time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC), start.Add(-15 * time.Minute), start.Add(time.Hour)}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Fatalf("%d: %v != %v", i, got[i], want[i])
		}
	}
	if n := len(Triggers(ev, start, time.Time{}, time.UTC)); n != 2 {
		t.Fatalf("sin fin, la alarma relativa al fin no cuenta: %d", n)
	}
}
