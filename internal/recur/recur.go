// Package recur calcula el siguiente vencimiento de una tarea repetitiva. Es un
// port literal de RepeatTaskHelper.computeNextDueDate de DavTasks (Tasks.org),
// incluidos sus casos particulares, para que el escritorio y el móvil adelanten
// una tarea a la misma fecha. La tabla testdata/repeat-vectors.tsv es la misma
// que ejecuta DavTasks en su CI.
package recur

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// Due es un vencimiento. Sin hora, T es la medianoche local de ese día.
type Due struct {
	T       time.Time
	HasTime bool
}

// IsZero indica que no hay vencimiento.
func (d Due) IsZero() bool { return d.T.IsZero() }

// ErrUnsupported indica una regla que no se puede interpretar.
var ErrUnsupported = errors.New("regla de repetición no válida")

var untilDate = regexp.MustCompile(`(?i)(?:^|;)UNTIL=(\d{8})(?:;|$)`)

// Rule es una regla ya interpretada.
type Rule struct {
	opt       rrule.ROption
	untilDay  bool // UNTIL sin hora en el texto original
	untilDate time.Time
}

// Parse interpreta un RRULE (con o sin el prefijo "RRULE:") en la zona loc.
func Parse(text string, loc *time.Location) (*Rule, error) {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(strings.TrimPrefix(text, "RRULE:"), "rrule:")
	opt, err := rrule.StrToROptionInLocation(text, loc)
	if err != nil {
		return nil, ErrUnsupported
	}
	r := &Rule{opt: *opt}
	if m := untilDate.FindStringSubmatch(text); m != nil {
		d, err := time.ParseInLocation("20060102", m[1], loc)
		if err == nil {
			r.untilDay, r.untilDate = true, d
		}
	}
	return r, nil
}

// Count devuelve COUNT, o 0 si no hay.
func (r *Rule) Count() int { return r.opt.Count }

func isSubday(f rrule.Frequency) bool {
	return f == rrule.HOURLY || f == rrule.MINUTELY || f == rrule.SECONDLY
}

func endOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 23, 59, 59, 999_000_000, t.Location())
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// calendarDay numera los días como java.util.Calendar: domingo 1 ... sábado 7.
func calendarDay(wd time.Weekday) int { return int(wd) + 1 }

func weekdayCalendarDay(w rrule.Weekday) int {
	// rrule-go numera lunes 0 ... domingo 6.
	return (w.Day()+1)%7 + 1
}

// Next calcula el siguiente vencimiento como RepeatTaskHelper.computeNextDueDate.
// completed es la fecha de finalización (cero si la tarea no está completada) y
// now la hora actual, que se usa cuando falta alguno de los dos datos. ok es
// false cuando la serie termina (UNTIL o sin más ocurrencias).
func Next(rule *Rule, due Due, completed time.Time, fromCompletion bool, now time.Time) (next Due, ok bool) {
	loc := now.Location()
	opt := rule.opt
	// initRRule: BYDAY solo cuenta en reglas semanales y mensuales.
	if opt.Freq != rrule.WEEKLY && opt.Freq != rrule.MONTHLY {
		opt.Byweekday = nil
	}
	// UNTIL con fecha: incluye todo ese día (en DavTasks solo para tareas con
	// hora; para tareas sin hora la comparación por fechas da el mismo resultado).
	if rule.untilDay {
		opt.Until = endOfDay(rule.untilDate)
	}

	original := setUpStartDate(due, completed, fromCompletion, opt.Freq, now, loc)
	hasTime := due.HasTime

	var t time.Time
	switch {
	case isSubday(opt.Freq):
		return handleSubdayRepeat(original, opt), true
	case opt.Freq == rrule.WEEKLY && len(opt.Byweekday) > 0 && fromCompletion:
		return handleWeeklyRepeatAfterComplete(opt, original, hasTime), true
	case opt.Freq == rrule.MONTHLY && len(opt.Byweekday) == 0:
		return handleMonthlyRepeat(original, hasTime, opt)
	default:
		var found bool
		t, found = invokeRecurrence(opt, original, hasTime)
		if !found {
			return Due{}, false
		}
		return makeDue(t, hasTime), true
	}
}

// setUpStartDate reproduce el punto de partida de DavTasks: desde la
// finalización, la fecha de finalización con la hora del vencimiento; desde el
// vencimiento, el propio vencimiento (las tareas sin hora, a las 12:00).
func setUpStartDate(due Due, completed time.Time, fromCompletion bool, freq rrule.Frequency, now time.Time, loc *time.Location) time.Time {
	if fromCompletion {
		start := now
		if !completed.IsZero() {
			start = completed.In(loc)
		}
		if due.HasTime && !isSubday(freq) {
			d := due.T.In(loc)
			start = time.Date(start.Year(), start.Month(), start.Day(), d.Hour(), d.Minute(), d.Second(), 0, loc)
		}
		return start
	}
	if due.IsZero() {
		return now
	}
	if due.HasTime {
		return due.T.In(loc)
	}
	d := due.T.In(loc)
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, loc)
}

func makeDue(t time.Time, hasTime bool) Due {
	if hasTime {
		return Due{T: time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, t.Location()), HasTime: true}
	}
	return Due{T: dateOnly(t)}
}

func handleSubdayRepeat(start time.Time, opt rrule.ROption) Due {
	var unit time.Duration
	switch opt.Freq {
	case rrule.HOURLY:
		unit = time.Hour
	case rrule.MINUTELY:
		unit = time.Minute
	default:
		unit = time.Second
	}
	interval := opt.Interval
	if interval < 1 {
		interval = 1
	}
	step := unit * time.Duration(interval)
	if step < time.Minute {
		step = time.Minute
	}
	return makeDue(start.Add(step), true)
}

func handleWeeklyRepeatAfterComplete(opt rrule.ROption, original time.Time, hasTime bool) Due {
	days := make([]int, 0, len(opt.Byweekday))
	for _, w := range opt.Byweekday {
		days = append(days, weekdayCalendarDay(w))
	}
	sort.Ints(days)
	interval := opt.Interval
	if interval < 1 {
		interval = 1
	}
	// DavTasks suma semanas en milisegundos, no en días de calendario.
	date := original.Add(time.Duration(interval-1) * 7 * 24 * time.Hour)
	next := days[0]
	for _, d := range days {
		if d > calendarDay(date.Weekday()) {
			next = d
			break
		}
	}
	for {
		date = date.AddDate(0, 0, 1)
		if calendarDay(date.Weekday()) == next {
			break
		}
	}
	return makeDue(date, hasTime)
}

// plusMonths suma meses y, como kotlinx-datetime, ajusta al último día del mes
// cuando el día no existe (31 de enero + 1 mes = 28 de febrero).
func plusMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	if last := daysInMonth(first); d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func daysInMonth(t time.Time) int {
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
}

func handleMonthlyRepeat(original time.Time, hasTime bool, opt rrule.ROption) (Due, bool) {
	invoke := func() (Due, bool) {
		t, ok := invokeRecurrence(opt, original, hasTime)
		if !ok {
			return Due{}, false
		}
		return makeDue(t, hasTime), true
	}
	if len(opt.Bymonth) > 0 {
		return invoke()
	}
	var anchor int
	switch {
	case len(opt.Bymonthday) == 0:
		anchor = original.Day()
	case len(opt.Bymonthday) == 1 && opt.Bymonthday[0] > 0:
		anchor = opt.Bymonthday[0]
	default:
		return invoke()
	}
	interval := opt.Interval
	if interval < 1 {
		interval = 1
	}
	newDate := plusMonths(original, interval)
	if anchor <= daysInMonth(newDate) {
		return invoke()
	}
	t := time.Date(newDate.Year(), newDate.Month(), daysInMonth(newDate), newDate.Hour(), newDate.Minute(), newDate.Second(), 0, newDate.Location())
	if !opt.Until.IsZero() && t.After(endOfDay(opt.Until.In(t.Location()))) {
		return Due{}, false
	}
	return makeDue(t, hasTime), true
}

// invokeRecurrence es Recur.nextOccurrence de DavTasks: la primera ocurrencia
// posterior a la semilla, con la semilla como DTSTART. Sin hora, la semilla es
// la fecha; con hora, se fuerza la hora de la semilla (cambio de hora).
func invokeRecurrence(opt rrule.ROption, original time.Time, hasTime bool) (time.Time, bool) {
	seed := original
	if !hasTime {
		seed = dateOnly(original)
	}
	opt.Dtstart = seed
	r, err := rrule.NewRRule(opt)
	if err != nil {
		return time.Time{}, false
	}
	next := r.After(seed, false)
	if next.IsZero() {
		return time.Time{}, false
	}
	next = next.In(original.Location())
	if hasTime {
		next = time.Date(next.Year(), next.Month(), next.Day(), original.Hour(), original.Minute(), 0, 0, original.Location())
	}
	return next, true
}
