package tasks

import (
	"sort"
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/alarms"
)

// DefaultHour es la hora a la que se refieren las alarmas de una tarea con
// fecha pero sin hora.
const DefaultHour = 9

// at convierte una fecha de tarea en un instante. Sin hora, DefaultHour.
func at(d DateValue, loc *time.Location) time.Time {
	if d.Date == "" {
		return time.Time{}
	}
	if d.Time != "" {
		if t, err := time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Time, loc); err == nil {
			return t
		}
	}
	t, err := time.ParseInLocation("2006-01-02", d.Date, loc)
	if err != nil {
		return time.Time{}
	}
	return t.Add(DefaultHour * time.Hour)
}

// Alarms devuelve los avisos de una tarea en (from, to]. Con VALARM se usan
// sus alarmas; sin VALARM, una tarea con hora de vencimiento avisa a esa hora.
// Se respetan el pospuesto (X-MOZ-SNOOZE-TIME) y el último aviso atendido
// (X-MOZ-LASTACK) que escribe DavTasks.
func Alarms(href string, cal *ical.Calendar, from, to time.Time, loc *time.Location) []alarms.Alarm {
	comp := Master(cal)
	if comp == nil {
		return nil
	}
	t, err := FromCalendar(href, "", cal, loc)
	if err != nil || t.Completed {
		return nil
	}
	due, start := at(t.Due, loc), at(t.Start, loc)
	var times []time.Time
	hasAlarm := false
	for _, c := range comp.Children {
		if c.Name == ical.CompAlarm {
			hasAlarm = true
		}
	}
	if hasAlarm {
		times = alarms.Triggers(comp, start, due, loc)
	} else if t.Due.Time != "" {
		times = []time.Time{due}
	}
	lastAck := alarms.UTCStamp(comp, "X-MOZ-LASTACK", loc)
	if snooze := alarms.UTCStamp(comp, "X-MOZ-SNOOZE-TIME", loc); !snooze.IsZero() && snooze.After(lastAck) {
		times = append(times, snooze)
	}
	body := "Sin fecha"
	if t.Due.Date != "" {
		body = "Vence " + due.Format("02/01")
		if t.Due.Time != "" {
			body += " a las " + t.Due.Time
		}
	}
	var out []alarms.Alarm
	for _, x := range times {
		if !x.After(from) || x.After(to) || (!lastAck.IsZero() && !x.After(lastAck)) {
			continue
		}
		title := t.Title
		if title == "" {
			title = "(sin título)"
		}
		out = append(out, alarms.Alarm{Key: href + "@" + x.UTC().Format("20060102T150405Z"), At: x, Title: title, Body: body})
	}
	return out
}

// Alarms devuelve los avisos de las tareas en memoria (las listas leídas).
func (s *Service) Alarms(from, to time.Time) []alarms.Alarm {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc := s.loc()
	var out []alarms.Alarm
	for href, it := range s.items {
		out = append(out, Alarms(href, it.obj.Cal, from, to, loc)...)
	}
	return out
}

// Today resume las tareas pendientes que vencen hoy o antes.
type Today struct {
	Count   int
	Overdue int
	Titles  []string // las primeras, por fecha
}

// DueToday cuenta las tareas pendientes con vencimiento hasta hoy.
func (s *Service) DueToday(now time.Time) Today {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc := s.loc()
	today := now.In(loc).Format("2006-01-02")
	var due []Task
	for href, it := range s.items {
		t, err := FromCalendar(href, it.list, it.obj.Cal, loc)
		if err != nil || t.Completed || t.Due.Date == "" || t.Due.Date > today {
			continue
		}
		due = append(due, t)
	}
	sort.Slice(due, func(i, j int) bool { return due[i].Due.Date+due[i].Due.Time < due[j].Due.Date+due[j].Due.Time })
	r := Today{Count: len(due)}
	for i, t := range due {
		if t.Due.Date < today {
			r.Overdue++
		}
		if i < 3 {
			r.Titles = append(r.Titles, t.Title)
		}
	}
	return r
}
