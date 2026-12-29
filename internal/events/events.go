// Package events lee, expande y modifica eventos (VEVENT) de iCalendar.
//
// Las repeticiones se expanden en el cliente: RRULE, RDATE, EXDATE y
// excepciones con RECURRENCE-ID. Al modificar se cambian solo las propiedades
// que edita la interfaz; el resto (alarmas, asistentes, propiedades de otras
// apps) se conserva.
package events

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

const prodID = "-//jimenezgarciaca//DavTasks Desktop//ES"

// MaxOccurrences limita las ocurrencias que se generan por evento y consulta.
const MaxOccurrences = 2000

// Event es una ocurrencia tal como la ve la interfaz.
type Event struct {
	ID           string `json:"id"` // href, o href#clave para una ocurrencia
	Href         string `json:"href"`
	Calendar     string `json:"calendar"`
	UID          string `json:"uid"`
	Title        string `json:"title"`
	Location     string `json:"location"`
	Notes        string `json:"notes"`
	AllDay       bool   `json:"allDay"`
	Start        string `json:"start"` // AAAA-MM-DD o AAAA-MM-DDTHH:MM:SS local
	End          string `json:"end"`
	Recurring    bool   `json:"recurring"`
	RecurrenceID string `json:"recurrenceId"` // clave de la ocurrencia en una serie
	RRule        string `json:"rrule"`
	Override     bool   `json:"override"` // ocurrencia modificada respecto a la serie
	ReadOnly     bool   `json:"readOnly"` // suscripción: no se puede modificar

	Organizer string  `json:"organizer"` // correo de quien organiza, si hay invitados
	Guests    []Guest `json:"guests"`
	Invited   bool    `json:"invited"` // lo organiza otra persona: no se puede modificar
}

// Edit son los datos que la interfaz envía al guardar.
type Edit struct {
	Href         string `json:"href"`
	Calendar     string `json:"calendar"`
	Scope        string `json:"scope"` // "series" (o vacío) u "occurrence"
	RecurrenceID string `json:"recurrenceId"`
	// OccurrenceStart es el inicio de la ocurrencia desde la que se editó la
	// serie; con él se calcula el desplazamiento al cambiar la hora de la serie.
	OccurrenceStart string `json:"occurrenceStart"`
	Title           string `json:"title"`
	Location        string `json:"location"`
	Notes           string `json:"notes"`
	AllDay          bool   `json:"allDay"`
	Start           string `json:"start"`
	End             string `json:"end"`
	RRule           string `json:"rrule"`
	// Guests son los invitados. Sin valor (null) no se tocan.
	Guests *[]Guest `json:"guests"`
}

const (
	layoutDate  = "2006-01-02"
	layoutLocal = "2006-01-02T15:04:05"
)

// moment es un valor de fecha u hora de iCalendar ya interpretado.
type moment struct {
	t      time.Time // en la zona del valor
	allDay bool
	tzid   string // TZID original, si lo había
	utc    bool
}

// key identifica una ocurrencia con independencia de cómo se escribió.
func (m moment) key() string {
	if m.allDay {
		return "D" + m.t.Format("20060102")
	}
	return m.t.UTC().Format("20060102T150405Z")
}

// parseMoment interpreta DTSTART, DTEND, RECURRENCE-ID y valores de EXDATE o
// RDATE. Un TZID desconocido se trata como hora local.
func parseMoment(value string, params ical.Params, loc *time.Location) (moment, error) {
	v := strings.TrimSpace(value)
	if strings.EqualFold(params.Get(ical.ParamValue), "DATE") || len(v) == 8 {
		d, err := time.ParseInLocation("20060102", v, loc)
		if err != nil {
			return moment{}, err
		}
		return moment{t: d, allDay: true}, nil
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.ParseInLocation("20060102T150405Z", v, time.UTC)
		if err != nil {
			return moment{}, err
		}
		return moment{t: t, utc: true}, nil
	}
	zone := loc
	tzid := params.Get(ical.PropTimezoneID)
	if tzid != "" {
		if z, err := time.LoadLocation(strings.TrimPrefix(tzid, "/")); err == nil {
			zone = z
		}
	}
	t, err := time.ParseInLocation("20060102T150405", v, zone)
	if err != nil {
		return moment{}, err
	}
	return moment{t: t, tzid: tzid}, nil
}

func propMoment(comp *ical.Component, name string, loc *time.Location) (moment, bool, error) {
	p := comp.Props.Get(name)
	if p == nil || strings.TrimSpace(p.Value) == "" {
		return moment{}, false, nil
	}
	m, err := parseMoment(p.Value, p.Params, loc)
	return m, err == nil, err
}

// multiMoments lee todas las propiedades con ese nombre, con valores separados
// por comas (EXDATE, RDATE). Los periodos de RDATE se ignoran.
func multiMoments(comp *ical.Component, name string, loc *time.Location) []moment {
	var out []moment
	for _, p := range comp.Props.Values(name) {
		if strings.EqualFold(p.Params.Get(ical.ParamValue), "PERIOD") {
			continue
		}
		for _, v := range strings.Split(p.Value, ",") {
			if m, err := parseMoment(v, p.Params, loc); err == nil {
				out = append(out, m)
			}
		}
	}
	return out
}

func text(comp *ical.Component, name string) string {
	p := comp.Props.Get(name)
	if p == nil {
		return ""
	}
	return p.Value
}

func cancelled(comp *ical.Component) bool {
	return strings.EqualFold(text(comp, ical.PropStatus), "CANCELLED")
}

// split separa el evento principal de las excepciones.
func split(cal *ical.Calendar) (master *ical.Component, overrides []*ical.Component) {
	for _, c := range cal.Children {
		if c.Name != ical.CompEvent {
			continue
		}
		if c.Props.Get(ical.PropRecurrenceID) != nil {
			overrides = append(overrides, c)
		} else if master == nil {
			master = c
		}
	}
	return master, overrides
}

// span devuelve inicio y fin de un VEVENT. Sin DTEND ni DURATION, un evento de
// día completo dura un día y uno con hora, nada.
func span(comp *ical.Component, loc *time.Location) (start, end moment, err error) {
	start, ok, err := propMoment(comp, ical.PropDateTimeStart, loc)
	if err != nil || !ok {
		return moment{}, moment{}, errors.New("evento sin DTSTART válido")
	}
	if e, ok, err := propMoment(comp, ical.PropDateTimeEnd, loc); err == nil && ok && e.t.After(start.t) {
		e.allDay = start.allDay
		return start, e, nil
	}
	end = start
	if p := comp.Props.Get(ical.PropDuration); p != nil {
		if d, err := p.Duration(); err == nil && d > 0 {
			end.t = addDuration(start.t, d, start.allDay)
			return start, end, nil
		}
	}
	if start.allDay {
		end.t = start.t.AddDate(0, 0, 1)
	}
	return start, end, nil
}

// addDuration suma una duración; en días completos se cuentan días de
// calendario para no desplazarse con los cambios de hora.
func addDuration(t time.Time, d time.Duration, allDay bool) time.Time {
	if allDay && d%(24*time.Hour) == 0 {
		return t.AddDate(0, 0, int(d/(24*time.Hour)))
	}
	return t.Add(d)
}

func format(m time.Time, allDay bool, loc *time.Location) string {
	if allDay {
		return m.Format(layoutDate)
	}
	return m.In(loc).Format(layoutLocal)
}

func base(href, calendar string, comp *ical.Component) Event {
	return Event{
		ID:       href,
		Href:     href,
		Calendar: calendar,
		UID:      text(comp, ical.PropUID),
		Title:    text(comp, ical.PropSummary),
		Location: text(comp, ical.PropLocation),
		Notes:    text(comp, ical.PropDescription),

		Organizer: organizer(comp),
		Guests:    guests(comp),
	}
}

var untilDate = regexp.MustCompile(`(?i)UNTIL=\d{8}(;|$)`)

// Expand devuelve las ocurrencias del recurso que se solapan con [from, to).
func Expand(href, calendar string, cal *ical.Calendar, from, to time.Time, loc *time.Location) ([]Event, error) {
	return expand(href, calendar, cal, from, to, loc, nil)
}

// expand es Expand con una función que recibe, además, el componente de cada
// ocurrencia (para las alarmas).
func expand(href, calendar string, cal *ical.Calendar, from, to time.Time, loc *time.Location,
	hook func(comp *ical.Component, start, end moment, ev Event)) ([]Event, error) {
	master, overrides := split(cal)
	if master == nil && len(overrides) == 0 {
		return nil, errors.New("recurso sin eventos")
	}
	var out []Event
	emit := func(comp *ical.Component, start, end moment, ev Event) {
		if !end.t.After(from) && !(end.t.Equal(start.t) && !start.t.Before(from)) {
			return
		}
		if !start.t.Before(to) {
			return
		}
		ev.AllDay = start.allDay
		ev.Start = format(start.t, start.allDay, loc)
		ev.End = format(end.t, start.allDay, loc)
		out = append(out, ev)
		if hook != nil {
			hook(comp, start, end, ev)
		}
	}

	if master == nil {
		// Solo excepciones (invitaciones a una ocurrencia): se muestran tal cual.
		for _, o := range overrides {
			if cancelled(o) {
				continue
			}
			s, e, err := span(o, loc)
			if err != nil {
				continue
			}
			emit(o, s, e, base(href, calendar, o))
		}
		return out, nil
	}
	if cancelled(master) {
		return nil, nil
	}
	start, end, err := span(master, loc)
	if err != nil {
		return nil, err
	}
	rule := text(master, ical.PropRecurrenceRule)
	rdates := multiMoments(master, ical.PropRecurrenceDates, loc)
	if rule == "" && len(rdates) == 0 {
		emit(master, start, end, base(href, calendar, master))
		return out, nil
	}

	duration := end.t.Sub(start.t)
	days := 0
	if start.allDay {
		days = int(end.t.Sub(start.t).Round(24*time.Hour) / (24 * time.Hour))
		if days < 1 {
			days = 1
		}
	}
	excluded := map[string]bool{}
	for _, m := range multiMoments(master, ical.PropExceptionDates, loc) {
		m.allDay = start.allDay
		excluded[m.key()] = true
	}
	byKey := map[string]*ical.Component{}
	for _, o := range overrides {
		if rid, ok, _ := propMoment(o, ical.PropRecurrenceID, loc); ok {
			rid.allDay = start.allDay
			byKey[rid.key()] = o
		}
	}

	var starts []time.Time
	if rule != "" {
		opt, err := rrule.StrToROption(rule)
		if err != nil {
			return nil, fmt.Errorf("RRULE no válida: %w", err)
		}
		opt.Dtstart = start.t
		if untilDate.MatchString(rule) && !opt.Until.IsZero() {
			// UNTIL de tipo fecha: incluye ese día entero.
			u := opt.Until
			opt.Until = time.Date(u.Year(), u.Month(), u.Day(), 23, 59, 59, 0, start.t.Location())
		}
		r, err := rrule.NewRRule(*opt)
		if err != nil {
			return nil, fmt.Errorf("RRULE no válida: %w", err)
		}
		// Ocurrencias que empiezan antes de "to" y pueden terminar después de "from".
		windowStart := from.Add(-duration).Add(-time.Second)
		if start.allDay {
			windowStart = from.AddDate(0, 0, -days-1)
		}
		it := r.Iterator()
		for n := 0; n < 1_000_000; n++ {
			t, ok := it()
			if !ok || !t.Before(to) {
				break
			}
			if t.Before(windowStart) {
				continue
			}
			starts = append(starts, t)
			if len(starts) >= MaxOccurrences {
				break
			}
		}
	}
	// DTSTART siempre es la primera ocurrencia aunque no cumpla la regla.
	starts = append(starts, start.t)
	for _, m := range rdates {
		starts = append(starts, m.t)
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })

	seen := map[string]bool{}
	for _, t := range starts {
		occ := moment{t: t, allDay: start.allDay}
		k := occ.key()
		if seen[k] || excluded[k] {
			continue
		}
		seen[k] = true
		ev := base(href, calendar, master)
		ev.ID = href + "#" + k
		ev.Recurring = true
		ev.RecurrenceID = k
		ev.RRule = rule
		if o, ok := byKey[k]; ok {
			if cancelled(o) {
				continue
			}
			s, e, err := span(o, loc)
			if err != nil {
				continue
			}
			ov := base(href, calendar, o)
			ov.ID, ov.Recurring, ov.RecurrenceID, ov.RRule, ov.Override = ev.ID, true, k, rule, true
			emit(o, s, e, ov)
			continue
		}
		var e moment
		if start.allDay {
			e = moment{t: t.AddDate(0, 0, days), allDay: true}
		} else {
			e = moment{t: t.Add(duration)}
		}
		emit(master, occ, e, ev)
	}
	// Excepciones movidas a este intervalo desde una fecha que queda fuera.
	for k, o := range byKey {
		if seen[k] || excluded[k] || cancelled(o) {
			continue
		}
		s, e, err := span(o, loc)
		if err != nil {
			continue
		}
		ov := base(href, calendar, o)
		ov.ID, ov.Recurring, ov.RecurrenceID, ov.RRule, ov.Override = href+"#"+k, true, k, rule, true
		emit(o, s, e, ov)
	}
	return out, nil
}

// --- Escritura ---

// parseInput interpreta las fechas que envía la interfaz.
func parseInput(v string, allDay bool, loc *time.Location) (time.Time, error) {
	v = strings.TrimSpace(v)
	if allDay {
		if len(v) > 10 {
			v = v[:10]
		}
		return time.ParseInLocation(layoutDate, v, loc)
	}
	for _, l := range []string{layoutLocal, "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(l, v, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("fecha no válida: %q", v)
}

// Validate comprueba lo que llega de la interfaz.
func Validate(e Edit, loc *time.Location) (start, end time.Time, err error) {
	if strings.TrimSpace(e.Title) == "" {
		return start, end, errors.New("el evento necesita un título")
	}
	if len(e.Title) > 1000 || len(e.Location) > 1000 || len(e.Notes) > 100000 {
		return start, end, errors.New("texto demasiado largo")
	}
	if start, err = parseInput(e.Start, e.AllDay, loc); err != nil {
		return start, end, errors.New("fecha de inicio no válida")
	}
	if strings.TrimSpace(e.End) == "" {
		end = start
		if e.AllDay {
			end = start.AddDate(0, 0, 1)
		} else {
			end = start.Add(time.Hour)
		}
	} else if end, err = parseInput(e.End, e.AllDay, loc); err != nil {
		return start, end, errors.New("fecha de fin no válida")
	}
	if e.AllDay && !end.After(start) {
		// La interfaz envía el último día incluido; iCalendar usa el día siguiente.
		end = start.AddDate(0, 0, 1)
	}
	if end.Before(start) {
		return start, end, errors.New("el fin es anterior al inicio")
	}
	if r := strings.TrimSpace(e.RRule); r != "" {
		if _, err := rrule.StrToROption(r); err != nil {
			return start, end, errors.New("regla de repetición no válida")
		}
	}
	return start, end, nil
}

// zoneName da el TZID con que se escriben las horas nuevas: el nombre IANA de
// la zona local, o vacío si no lo hay (entonces se escribe en UTC).
func zoneName(loc *time.Location) string {
	n := loc.String()
	if n == "" || n == "Local" || n == "UTC" {
		return ""
	}
	return n
}

// setMoment escribe una propiedad de fecha. Sin día completo usa el TZID
// indicado (el original del evento o el local) o UTC.
func setMoment(comp *ical.Component, name string, t time.Time, allDay bool, tzid string) {
	p := ical.NewProp(name)
	switch {
	case allDay:
		p.Params.Set(ical.ParamValue, "DATE")
		p.Value = t.Format("20060102")
	case tzid != "":
		if z, err := time.LoadLocation(strings.TrimPrefix(tzid, "/")); err == nil {
			t = t.In(z)
		}
		p.Params.Set(ical.PropTimezoneID, tzid)
		p.Value = t.Format("20060102T150405")
	default:
		p.Value = t.UTC().Format("20060102T150405Z")
	}
	comp.Props.Set(p)
}

// formatLike escribe un instante con el mismo formato que una referencia
// (para EXDATE y RECURRENCE-ID, que deben coincidir con DTSTART).
func formatLike(t time.Time, ref moment, name string) *ical.Prop {
	p := ical.NewProp(name)
	switch {
	case ref.allDay:
		p.Params.Set(ical.ParamValue, "DATE")
		p.Value = t.Format("20060102")
	case ref.utc:
		p.Value = t.UTC().Format("20060102T150405Z")
	case ref.tzid != "":
		p.Params.Set(ical.PropTimezoneID, ref.tzid)
		p.Value = t.In(ref.t.Location()).Format("20060102T150405")
	default:
		p.Value = t.In(ref.t.Location()).Format("20060102T150405")
	}
	return p
}

func setText(comp *ical.Component, name, value string) {
	if value == "" {
		comp.Props.Del(name)
		return
	}
	if p := comp.Props.Get(name); p != nil && p.Value == value {
		return
	}
	comp.Props.Set(&ical.Prop{Name: name, Params: ical.Params{}, Value: value})
}

func touch(comp *ical.Component, now time.Time) {
	comp.Props.SetDateTime(ical.PropDateTimeStamp, now.UTC())
	comp.Props.SetDateTime(ical.PropLastModified, now.UTC())
	seq := 0
	if p := comp.Props.Get(ical.PropSequence); p != nil {
		fmt.Sscanf(p.Value, "%d", &seq)
	}
	comp.Props.Set(&ical.Prop{Name: ical.PropSequence, Params: ical.Params{}, Value: fmt.Sprint(seq + 1)})
}

// writeSpan escribe inicio y fin. Si el evento ya tenía hora con TZID se
// conserva esa zona; si no, se usa la local.
func writeSpan(comp *ical.Component, start, end time.Time, allDay bool, prev *moment, loc *time.Location) {
	tzid := zoneName(loc)
	if prev != nil && !prev.allDay {
		switch {
		case prev.tzid != "":
			tzid = prev.tzid
		case prev.utc && comp.Props.Get(ical.PropRecurrenceRule) == nil:
			tzid = ""
		}
	}
	setMoment(comp, ical.PropDateTimeStart, start, allDay, tzid)
	comp.Props.Del(ical.PropDuration)
	setMoment(comp, ical.PropDateTimeEnd, end, allDay, tzid)
}

// NewCalendar crea un recurso con un evento nuevo.
func NewCalendar(e Edit, loc *time.Location, now time.Time) (*ical.Calendar, string, error) {
	start, end, err := Validate(e, loc)
	if err != nil {
		return nil, "", err
	}
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropProductID, prodID)
	cal.Props.SetText(ical.PropVersion, "2.0")
	comp := ical.NewComponent(ical.CompEvent)
	uid := NewUID()
	comp.Props.SetText(ical.PropUID, uid)
	comp.Props.SetDateTime(ical.PropDateTimeStamp, now.UTC())
	comp.Props.SetDateTime(ical.PropCreated, now.UTC())
	setText(comp, ical.PropSummary, strings.TrimSpace(e.Title))
	setText(comp, ical.PropLocation, strings.TrimSpace(e.Location))
	setText(comp, ical.PropDescription, e.Notes)
	if r := strings.TrimSpace(e.RRule); r != "" {
		comp.Props.Set(&ical.Prop{Name: ical.PropRecurrenceRule, Params: ical.Params{}, Value: r})
	}
	writeSpan(comp, start, end, e.AllDay, nil, loc)
	cal.Children = append(cal.Children, comp)
	return cal, uid, nil
}

// ApplyEdit aplica una edición de la serie (o de un evento simple) o de una
// ocurrencia.
func ApplyEdit(cal *ical.Calendar, e Edit, loc *time.Location, now time.Time) error {
	start, end, err := Validate(e, loc)
	if err != nil {
		return err
	}
	master, overrides := split(cal)
	if e.Scope == "occurrence" && e.RecurrenceID != "" {
		return editOccurrence(cal, master, overrides, e, start, end, loc, now)
	}
	if master == nil {
		if len(overrides) != 1 {
			return errors.New("evento sin serie principal: edite la ocurrencia")
		}
		master = overrides[0]
	}
	prevStart, prevEnd, err := span(master, loc)
	if err != nil {
		return err
	}
	setText(master, ical.PropSummary, strings.TrimSpace(e.Title))
	setText(master, ical.PropLocation, strings.TrimSpace(e.Location))
	setText(master, ical.PropDescription, e.Notes)

	recurring := master.Props.Get(ical.PropRecurrenceRule) != nil || master.Props.Get(ical.PropRecurrenceDates) != nil
	if master.Props.Get(ical.PropRecurrenceID) == nil {
		if r := strings.TrimSpace(e.RRule); r != "" {
			if text(master, ical.PropRecurrenceRule) != r {
				master.Props.Set(&ical.Prop{Name: ical.PropRecurrenceRule, Params: ical.Params{}, Value: r})
			}
		} else {
			master.Props.Del(ical.PropRecurrenceRule)
		}
	}

	if recurring && e.OccurrenceStart != "" {
		// Editar la serie desde una ocurrencia: se aplica el desplazamiento a la
		// serie, no la fecha de esa ocurrencia.
		occ, err := parseInput(e.OccurrenceStart, prevStart.allDay, loc)
		if err != nil {
			return errors.New("ocurrencia no válida")
		}
		if e.AllDay != prevStart.allDay {
			return errors.New("para cambiar una serie entre día completo y con hora, edite el evento original")
		}
		delta := start.Sub(occ)
		dur := end.Sub(start)
		if e.AllDay {
			ds := calendarDays(occ, start)
			newStart := prevStart.t.AddDate(0, 0, ds)
			writeSpan(master, newStart, newStart.AddDate(0, 0, calendarDays(start, end)), true, &prevStart, loc)
			shiftExceptions(master, overrides, func(t time.Time) time.Time { return t.AddDate(0, 0, ds) }, loc)
		} else {
			newStart := prevStart.t.Add(delta)
			writeSpan(master, newStart, newStart.Add(dur), false, &prevStart, loc)
			if delta != 0 {
				shiftExceptions(master, overrides, func(t time.Time) time.Time { return t.Add(delta) }, loc)
			}
		}
	} else if e.AllDay != prevStart.allDay || !start.Equal(prevStart.t) || !end.Equal(prevEnd.t) {
		writeSpan(master, start, end, e.AllDay, &prevStart, loc)
		if recurring && e.AllDay != prevStart.allDay {
			// Las excepciones ya no coinciden con el tipo de DTSTART.
			master.Props.Del(ical.PropExceptionDates)
			removeOverrides(cal)
		}
	}
	if master.Props.Get(ical.PropRecurrenceID) == nil &&
		master.Props.Get(ical.PropRecurrenceRule) == nil && master.Props.Get(ical.PropRecurrenceDates) == nil {
		// Ya no se repite: sobran las exclusiones y las excepciones.
		master.Props.Del(ical.PropExceptionDates)
		removeOverrides(cal)
	}
	touch(master, now)
	return nil
}

func calendarDays(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 12, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 12, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Round(24*time.Hour) / (24 * time.Hour))
}

// shiftExceptions desplaza EXDATE y RECURRENCE-ID para que sigan señalando las
// mismas ocurrencias tras mover la serie.
func shiftExceptions(master *ical.Component, overrides []*ical.Component, shift func(time.Time) time.Time, loc *time.Location) {
	ref, _, _ := propMoment(master, ical.PropDateTimeStart, loc)
	var ex []*ical.Prop
	for _, m := range multiMoments(master, ical.PropExceptionDates, loc) {
		ex = append(ex, formatLike(shift(m.t), ref, ical.PropExceptionDates))
	}
	master.Props.Del(ical.PropExceptionDates)
	for _, p := range ex {
		master.Props.Add(p)
	}
	for _, o := range overrides {
		if rid, ok, _ := propMoment(o, ical.PropRecurrenceID, loc); ok {
			p := formatLike(shift(rid.t), ref, ical.PropRecurrenceID)
			if r := o.Props.Get(ical.PropRecurrenceID).Params.Get("RANGE"); r != "" {
				p.Params.Set("RANGE", r)
			}
			o.Props.Set(p)
		}
	}
}

func removeOverrides(cal *ical.Calendar) {
	kept := cal.Children[:0]
	for _, c := range cal.Children {
		if c.Name == ical.CompEvent && c.Props.Get(ical.PropRecurrenceID) != nil {
			continue
		}
		kept = append(kept, c)
	}
	cal.Children = kept
}

// keyTime convierte la clave de una ocurrencia en el instante original.
func keyTime(key string, ref moment) (time.Time, error) {
	if strings.HasPrefix(key, "D") {
		return time.ParseInLocation("20060102", key[1:], ref.t.Location())
	}
	return time.ParseInLocation("20060102T150405Z", key, time.UTC)
}

func findOverride(overrides []*ical.Component, key string, allDay bool, loc *time.Location) *ical.Component {
	for _, o := range overrides {
		if rid, ok, _ := propMoment(o, ical.PropRecurrenceID, loc); ok {
			rid.allDay = allDay
			if rid.key() == key {
				return o
			}
		}
	}
	return nil
}

// copyable son las propiedades de la serie que no pasan a una excepción.
var notCopied = map[string]bool{
	ical.PropRecurrenceRule:  true,
	ical.PropRecurrenceDates: true,
	ical.PropExceptionDates:  true,
	"EXRULE":                 true,
	ical.PropDateTimeStart:   true,
	ical.PropDateTimeEnd:     true,
	ical.PropDuration:        true,
	ical.PropRecurrenceID:    true,
}

func editOccurrence(cal *ical.Calendar, master *ical.Component, overrides []*ical.Component, e Edit, start, end time.Time, loc *time.Location, now time.Time) error {
	if master == nil {
		return errors.New("evento sin serie principal")
	}
	ref, _, err := span(master, loc)
	if err != nil {
		return err
	}
	if e.AllDay != ref.allDay {
		return errors.New("una ocurrencia no puede cambiar entre día completo y con hora")
	}
	o := findOverride(overrides, e.RecurrenceID, ref.allDay, loc)
	if o == nil {
		orig, err := keyTime(e.RecurrenceID, ref)
		if err != nil {
			return errors.New("ocurrencia no válida")
		}
		o = ical.NewComponent(ical.CompEvent)
		for name, props := range master.Props {
			if notCopied[name] {
				continue
			}
			for _, p := range props {
				cp := p
				cp.Params = ical.Params{}
				for k, v := range p.Params {
					cp.Params[k] = append([]string(nil), v...)
				}
				o.Props.Add(&cp)
			}
		}
		for _, child := range master.Children {
			o.Children = append(o.Children, child)
		}
		o.Props.Set(formatLike(orig, ref, ical.PropRecurrenceID))
		cal.Children = append(cal.Children, o)
	}
	prev, _, _ := propMoment(o, ical.PropDateTimeStart, loc)
	if prev.t.IsZero() {
		prev = ref
	}
	setText(o, ical.PropSummary, strings.TrimSpace(e.Title))
	setText(o, ical.PropLocation, strings.TrimSpace(e.Location))
	setText(o, ical.PropDescription, e.Notes)
	tzid := ref.tzid
	if ref.utc || (!ref.allDay && tzid == "") {
		tzid = zoneName(loc)
	}
	if prev.tzid != "" {
		tzid = prev.tzid
	}
	setMoment(o, ical.PropDateTimeStart, start, e.AllDay, tzid)
	o.Props.Del(ical.PropDuration)
	setMoment(o, ical.PropDateTimeEnd, end, e.AllDay, tzid)
	touch(o, now)
	return nil
}

// DeleteOccurrence excluye una ocurrencia de la serie (EXDATE) y quita su
// excepción si la había.
func DeleteOccurrence(cal *ical.Calendar, key string, loc *time.Location, now time.Time) error {
	master, overrides := split(cal)
	if master == nil {
		return errors.New("evento sin serie principal")
	}
	ref, _, err := span(master, loc)
	if err != nil {
		return err
	}
	orig, err := keyTime(key, ref)
	if err != nil {
		return errors.New("ocurrencia no válida")
	}
	if o := findOverride(overrides, key, ref.allDay, loc); o != nil {
		kept := cal.Children[:0]
		for _, c := range cal.Children {
			if c != o {
				kept = append(kept, c)
			}
		}
		cal.Children = kept
	}
	for _, m := range multiMoments(master, ical.PropExceptionDates, loc) {
		m.allDay = ref.allDay
		if m.key() == key {
			touch(master, now)
			return nil
		}
	}
	master.Props.Add(formatLike(orig, ref, ical.PropExceptionDates))
	touch(master, now)
	return nil
}

// NewUID genera un UID aleatorio con forma de UUID v4.
func NewUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func encodeDecode(cal *ical.Calendar) (*ical.Calendar, error) {
	var buf bytes.Buffer
	if err := ical.NewEncoder(&buf).Encode(cal); err != nil {
		return nil, err
	}
	return ical.NewDecoder(&buf).Decode()
}
