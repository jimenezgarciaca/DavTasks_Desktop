// Package alarms calcula cuándo suenan las alarmas (VALARM) de tareas y
// eventos, y define el aviso que se muestra.
package alarms

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// Alarm es un aviso a mostrar en un momento dado.
type Alarm struct {
	Key   string    // único por objeto, ocurrencia y momento
	At    time.Time // cuándo
	Title string
	Body  string
}

var durRe = regexp.MustCompile(`^([+-])?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// ParseDuration lee una duración de RFC 5545 (-PT15M, P1D, -P1DT2H…).
func ParseDuration(v string) (time.Duration, error) {
	m := durRe.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(v)))
	if m == nil || v == "P" || strings.HasSuffix(strings.ToUpper(v), "T") {
		return 0, errors.New("duración no válida")
	}
	n := func(s string) time.Duration {
		if s == "" {
			return 0
		}
		x, _ := strconv.Atoi(s)
		return time.Duration(x)
	}
	d := n(m[2])*7*24*time.Hour + n(m[3])*24*time.Hour + n(m[4])*time.Hour + n(m[5])*time.Minute + n(m[6])*time.Second
	if m[1] == "-" {
		d = -d
	}
	return d, nil
}

// Triggers devuelve los momentos en que suenan las alarmas de un componente.
// start y end son el inicio y el fin (en tareas, DTSTART y DUE); un valor
// cero anula las alarmas relativas a él. Se ignoran las alarmas de correo.
func Triggers(comp *ical.Component, start, end time.Time, loc *time.Location) []time.Time {
	var out []time.Time
	for _, a := range comp.Children {
		if a.Name != ical.CompAlarm {
			continue
		}
		if p := a.Props.Get(ical.PropAction); p != nil && strings.EqualFold(p.Value, "EMAIL") {
			continue
		}
		tr := a.Props.Get(ical.PropTrigger)
		if tr == nil {
			continue
		}
		v := strings.TrimSpace(tr.Value)
		if strings.EqualFold(tr.Params.Get(ical.ParamValue), "DATE-TIME") || (len(v) >= 15 && !strings.HasPrefix(strings.ToUpper(v), "P") && !strings.HasPrefix(v, "-") && !strings.HasPrefix(v, "+")) {
			if t, err := absolute(v, loc); err == nil {
				out = append(out, t)
			}
			continue
		}
		d, err := ParseDuration(v)
		if err != nil {
			continue
		}
		base := start
		if strings.EqualFold(tr.Params.Get("RELATED"), "END") {
			base = end
		}
		if base.IsZero() {
			continue
		}
		out = append(out, base.Add(d))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

func absolute(v string, loc *time.Location) (time.Time, error) {
	if strings.HasSuffix(v, "Z") {
		return time.ParseInLocation("20060102T150405Z", v, time.UTC)
	}
	return time.ParseInLocation("20060102T150405", v, loc)
}

// UTCStamp lee una propiedad de fecha y hora en UTC (X-MOZ-SNOOZE-TIME,
// X-MOZ-LASTACK). Devuelve cero si no hay o no se entiende.
func UTCStamp(comp *ical.Component, name string, loc *time.Location) time.Time {
	p := comp.Props.Get(name)
	if p == nil {
		return time.Time{}
	}
	t, err := absolute(strings.TrimSpace(p.Value), loc)
	if err != nil {
		return time.Time{}
	}
	return t
}
