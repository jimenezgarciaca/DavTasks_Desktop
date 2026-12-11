package events

import (
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/alarms"
)

// Alarms devuelve los avisos (VALARM) de un recurso que suenan en (from, to].
// Se miran las ocurrencias de una semana después y un día antes, para cubrir
// alarmas que suenan antes o después del evento.
func Alarms(href string, cal *ical.Calendar, from, to time.Time, loc *time.Location) []alarms.Alarm {
	var out []alarms.Alarm
	hook := func(comp *ical.Component, start, end moment, ev Event) {
		for _, at := range alarms.Triggers(comp, start.t, end.t, loc) {
			if !at.After(from) || at.After(to) {
				continue
			}
			out = append(out, alarms.Alarm{
				Key:   ev.ID + "@" + at.UTC().Format("20060102T150405Z"),
				At:    at,
				Title: titleOr(ev.Title),
				Body:  when(start, end, loc, ev.Location),
			})
		}
	}
	_, _ = expand(href, "", cal, from.AddDate(0, 0, -1), to.AddDate(0, 0, 8), loc, hook)
	return out
}

func titleOr(t string) string {
	if t == "" {
		return "(sin título)"
	}
	return t
}

func when(start, end moment, loc *time.Location, location string) string {
	var s string
	if start.allDay {
		s = "Todo el día, " + start.t.Format("02/01")
	} else {
		s = start.t.In(loc).Format("02/01 15:04")
		if !end.t.Equal(start.t) {
			s += " – " + end.t.In(loc).Format("15:04")
		}
	}
	if location != "" {
		s += " · " + location
	}
	return s
}
