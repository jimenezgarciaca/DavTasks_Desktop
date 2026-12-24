package events

import (
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// RFC 5545 pide un VTIMEZONE por cada TZID usado. Davis y DAVx5 entienden los
// nombres IANA sin él, pero otros clientes (y los correos de invitación) no
// siempre. Se genera a partir de las reglas actuales de la zona: un STANDARD y
// un DAYLIGHT con regla anual, o un único STANDARD si la zona no cambia de hora.
// Si las transiciones no siguen una regla anual estable, no se escribe nada.

const vtzStart = 1970

type transition struct {
	at       time.Time // instante UTC
	from, to int       // desplazamientos en segundos
	name     string    // abreviatura tras el cambio
}

// transitions devuelve los cambios de hora de la zona en el año dado.
func transitions(loc *time.Location, year int) []transition {
	var out []transition
	t := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	end := t.AddDate(1, 0, 0)
	for i := 0; i < 8; i++ {
		_, zend := t.In(loc).ZoneBounds()
		if zend.IsZero() || !zend.Before(end) {
			break
		}
		_, from := zend.Add(-time.Second).In(loc).Zone()
		name, to := zend.In(loc).Zone()
		if from != to {
			out = append(out, transition{at: zend.UTC(), from: from, to: to, name: name})
		}
		t = zend
	}
	return out
}

type yearlyRule struct {
	month   time.Month
	weekday time.Weekday
	nth     int // 1..4, o -1 para el último
	clock   time.Duration
}

func ruleOf(tr transition) yearlyRule {
	wall := tr.at.Add(time.Duration(tr.from) * time.Second) // hora local antes del cambio
	d := wall.Day()
	nth := (d-1)/7 + 1
	if d+7 > daysIn(wall.Year(), wall.Month()) {
		nth = -1
	}
	clock := time.Duration(wall.Hour())*time.Hour + time.Duration(wall.Minute())*time.Minute + time.Duration(wall.Second())*time.Second
	return yearlyRule{month: wall.Month(), weekday: wall.Weekday(), nth: nth, clock: clock}
}

func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// date da el día del año en que cae la regla (hora local, sin zona).
func (r yearlyRule) date(year int) time.Time {
	var d int
	if r.nth > 0 {
		first := time.Date(year, r.month, 1, 0, 0, 0, 0, time.UTC)
		d = 1 + (int(r.weekday)-int(first.Weekday())+7)%7 + (r.nth-1)*7
	} else {
		last := time.Date(year, r.month, daysIn(year, r.month), 0, 0, 0, 0, time.UTC)
		d = last.Day() - (int(last.Weekday())-int(r.weekday)+7)%7
	}
	return time.Date(year, r.month, d, 0, 0, 0, 0, time.UTC).Add(r.clock)
}

func (r yearlyRule) rrule() string {
	day := [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}[r.weekday]
	return fmt.Sprintf("FREQ=YEARLY;BYMONTH=%d;BYDAY=%d%s", int(r.month), r.nth, day)
}

func offset(sec int) string {
	sign := "+"
	if sec < 0 {
		sign, sec = "-", -sec
	}
	s := fmt.Sprintf("%s%02d%02d", sign, sec/3600, sec%3600/60)
	if sec%60 != 0 {
		s += fmt.Sprintf("%02d", sec%60)
	}
	return s
}

func tzName(name string) string {
	if name == "" || strings.ContainsAny(name[:1], "+-0123456789") {
		return ""
	}
	return name
}

// VTimezone genera el VTIMEZONE de una zona con las reglas vigentes en el año
// dado; nil si no se puede describir con una regla anual.
func VTimezone(tzid string, loc *time.Location, year int) *ical.Component {
	tz := ical.NewComponent(ical.CompTimezone)
	tz.Props.SetText(ical.PropTimezoneID, tzid)
	trs := transitions(loc, year)
	if len(trs) == 0 {
		// Sin cambios de hora en este año ni en los próximos.
		for y := year + 1; y <= year+10; y++ {
			if len(transitions(loc, y)) != 0 {
				return nil
			}
		}
		name, off := time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone()
		std := ical.NewComponent(ical.CompTimezoneStandard)
		setRawProp(std, ical.PropDateTimeStart, fmt.Sprintf("%d0101T000000", vtzStart))
		setRawProp(std, ical.PropTimezoneOffsetFrom, offset(off))
		setRawProp(std, ical.PropTimezoneOffsetTo, offset(off))
		if n := tzName(name); n != "" {
			std.Props.SetText(ical.PropTimezoneName, n)
		}
		tz.Children = append(tz.Children, std)
		return tz
	}
	if len(trs) != 2 {
		return nil
	}
	rules := []yearlyRule{ruleOf(trs[0]), ruleOf(trs[1])}
	// La regla tiene que reproducir los cambios de los próximos diez años.
	for y := year; y <= year+10; y++ {
		got := transitions(loc, y)
		if len(got) != 2 {
			return nil
		}
		for i, g := range got {
			want := rules[i].date(y).Add(-time.Duration(g.from) * time.Second)
			if !want.Equal(g.at) || g.from != trs[i].from || g.to != trs[i].to {
				return nil
			}
		}
	}
	for i, tr := range trs {
		kind := ical.CompTimezoneStandard
		if tr.to > tr.from {
			kind = ical.CompTimezoneDaylight
		}
		c := ical.NewComponent(kind)
		setRawProp(c, ical.PropDateTimeStart, rules[i].date(vtzStart).Format("20060102T150405"))
		setRawProp(c, ical.PropRecurrenceRule, rules[i].rrule())
		setRawProp(c, ical.PropTimezoneOffsetFrom, offset(tr.from))
		setRawProp(c, ical.PropTimezoneOffsetTo, offset(tr.to))
		if n := tzName(tr.name); n != "" {
			c.Props.SetText(ical.PropTimezoneName, n)
		}
		tz.Children = append(tz.Children, c)
	}
	return tz
}

func setRawProp(c *ical.Component, name, value string) {
	c.Props.Set(&ical.Prop{Name: name, Params: ical.Params{}, Value: value})
}

// ensureTimezones añade un VTIMEZONE por cada TZID de los eventos que no lo
// tenga ya. No toca los VTIMEZONE existentes ni los TZID que no son IANA.
func ensureTimezones(cal *ical.Calendar, year int) {
	have := map[string]bool{}
	for _, c := range cal.Children {
		if c.Name == ical.CompTimezone {
			if p := c.Props.Get(ical.PropTimezoneID); p != nil {
				have[p.Value] = true
			}
		}
	}
	var add []*ical.Component
	for _, c := range cal.Children {
		if c.Name != ical.CompEvent {
			continue
		}
		for _, props := range c.Props {
			for _, p := range props {
				tzid := p.Params.Get(ical.PropTimezoneID)
				if tzid == "" || have[tzid] {
					continue
				}
				have[tzid] = true
				loc, err := time.LoadLocation(strings.TrimPrefix(tzid, "/"))
				if err != nil {
					continue
				}
				if tz := VTimezone(tzid, loc, year); tz != nil {
					add = append(add, tz)
				}
			}
		}
	}
	if len(add) > 0 {
		cal.Children = append(add, cal.Children...)
	}
}
