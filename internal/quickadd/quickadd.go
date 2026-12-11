// Package quickadd interpreta el texto de alta rápida con la misma sintaxis que
// DavTasks (QuickAddParser.kt):
//
//   - #etiqueta, #(dos palabras)
//   - @hoy @mañana @pasado @lunes @finde @3d @2s @15/12 @2026-12-15 @17:30
//   - +Lista, +(Lista con espacios)
//   - ! !! !!! (baja, media, alta) o !alta !media !baja !ninguna
//   - *diaria *semanal *mensual *anual *laborables *lunes,jueves *2s
//   - \#texto deja el símbolo en el título
//
// Un marcador cuyo valor no se entiende se deja en el título.
package quickadd

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Prioridades en valores de iCalendar, como las escribe DavTasks.
const (
	PriorityNone   = 0
	PriorityHigh   = 1
	PriorityMedium = 5
	PriorityLow    = 9
)

// MaxLines es el máximo de tareas que se crean de una vez.
const MaxLines = 100

// Result es lo que se ha reconocido en una línea.
type Result struct {
	Title    string   `json:"title"`
	Tags     []string `json:"tags"`
	List     string   `json:"list"`
	Date     string   `json:"date"` // AAAA-MM-DD o vacío
	Time     string   `json:"time"` // HH:MM o vacío
	Priority *int     `json:"priority"`
	RRule    string   `json:"rrule"`
}

const symbols = "#@+!*"

// Parse interpreta una línea. now da la fecha y hora de referencia en la zona local.
func Parse(text string, now time.Time) Result {
	var title []string
	r := Result{Tags: []string{}}
	today := dateOf(now)
	var date, tim *time.Time

	for _, token := range tokenize(text) {
		runes := []rune(token)
		prefix := runes[0]
		raw := string(runes[1:])
		value := strings.TrimSpace(raw)
		if len(raw) >= 2 && strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")") {
			value = strings.TrimSpace(raw[1 : len(raw)-1])
		}
		consumed := false
		switch {
		case prefix == '\\' && len(raw) > 0 && strings.ContainsRune(symbols, []rune(raw)[0]):
			title = append(title, raw)
			consumed = true
		case prefix == '#' && value != "":
			if !containsFold(r.Tags, value) {
				r.Tags = append(r.Tags, value)
			}
			consumed = true
		case prefix == '+' && value != "":
			r.List = value
			consumed = true
		case prefix == '!':
			if p, ok := parsePriority(raw); ok {
				r.Priority = &p
				consumed = true
			}
		case prefix == '@':
			if t, ok := parseTime(value); ok {
				tim = &t
				consumed = true
			} else if d, ok := parseDate(value, today); ok {
				date = &d
				consumed = true
			}
		case prefix == '*':
			if rule, ok := parseRecurrence(value); ok {
				r.RRule = rule
				consumed = true
			}
		}
		if !consumed {
			title = append(title, token)
		}
	}

	if tim != nil && date == nil {
		at := time.Date(today.Year(), today.Month(), today.Day(), tim.Hour(), tim.Minute(), 0, 0, now.Location())
		d := today
		if !at.After(now) {
			d = today.AddDate(0, 0, 1)
		}
		date = &d
	}
	if r.RRule != "" && date == nil {
		d := today
		date = &d
	}
	if date != nil {
		r.Date = date.Format("2006-01-02")
	}
	if tim != nil {
		r.Time = tim.Format("15:04")
	}
	r.Title = strings.Join(title, " ")
	return r
}

func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func containsFold(list []string, v string) bool {
	for _, s := range list {
		if strings.EqualFold(s, v) {
			return true
		}
	}
	return false
}

// tokenize separa por espacios; un paréntesis justo tras un símbolo agrupa hasta el cierre.
func tokenize(text string) []string {
	r := []rune(text)
	var tokens []string
	i := 0
	for i < len(r) {
		for i < len(r) && unicode.IsSpace(r[i]) {
			i++
		}
		if i >= len(r) {
			break
		}
		start := i
		if i+1 < len(r) && r[i+1] == '(' && !unicode.IsLetter(r[i]) && !unicode.IsDigit(r[i]) {
			if end := indexRune(r, ')', i+2); end != -1 {
				tokens = append(tokens, string(r[start:end+1]))
				i = end + 1
				continue
			}
		}
		for i < len(r) && !unicode.IsSpace(r[i]) {
			i++
		}
		tokens = append(tokens, string(r[start:i]))
	}
	return tokens
}

func indexRune(r []rune, c rune, from int) int {
	for i := from; i < len(r); i++ {
		if r[i] == c {
			return i
		}
	}
	return -1
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")

func normalize(s string) string { return accents.Replace(strings.ToLower(s)) }

func parsePriority(raw string) (int, bool) {
	v := normalize(strings.TrimSuffix(strings.TrimPrefix(raw, "("), ")"))
	if strings.Trim(v, "!") == "" {
		switch len(v) {
		case 0:
			return PriorityLow, true
		case 1:
			return PriorityMedium, true
		default:
			return PriorityHigh, true
		}
	}
	switch v {
	case "alta", "a", "high", "h":
		return PriorityHigh, true
	case "media", "m", "medium":
		return PriorityMedium, true
	case "baja", "b", "low", "l":
		return PriorityLow, true
	case "ninguna", "no", "none":
		return PriorityNone, true
	}
	return 0, false
}

var weekdays = map[string]time.Weekday{}

func init() {
	add := func(d time.Weekday, names ...string) {
		for _, n := range names {
			weekdays[n] = d
		}
	}
	add(time.Monday, "lunes", "lun", "lu", "monday", "mon")
	add(time.Tuesday, "martes", "mar", "ma", "tuesday", "tue")
	add(time.Wednesday, "miercoles", "mie", "mi", "wednesday", "wed")
	add(time.Thursday, "jueves", "jue", "ju", "thursday", "thu")
	add(time.Friday, "viernes", "vie", "vi", "friday", "fri")
	add(time.Saturday, "sabado", "sab", "sa", "saturday", "sat")
	add(time.Sunday, "domingo", "dom", "do", "sunday", "sun")
}

var (
	relative = regexp.MustCompile(`^(\d{1,3})\s*(d|dias?|days?|s|w|semanas?|weeks?|m|meses|mes|months?|a|y|anos?|years?)$`)
	dayMonth = regexp.MustCompile(`^(\d{1,2})[/.\-](\d{1,2})(?:[/.\-](\d{2}|\d{4}))?$`)
	iso      = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
)

func parseDate(value string, today time.Time) (time.Time, bool) {
	v := normalize(value)
	switch v {
	case "hoy", "today":
		return today, true
	case "manana", "tomorrow":
		return today.AddDate(0, 0, 1), true
	case "pasado", "pasadomanana", "pasado-manana":
		return today.AddDate(0, 0, 2), true
	case "semana", "proxima-semana", "nextweek", "next-week":
		return today.AddDate(0, 0, 7), true
	case "finde", "weekend":
		return next(today, time.Saturday), true
	}
	if d, ok := weekdays[v]; ok {
		return next(today, d), true
	}
	if m := relative.FindStringSubmatch(v); m != nil {
		n, _ := strconv.Atoi(m[1])
		switch m[2][0] {
		case 'd':
			return today.AddDate(0, 0, n), true
		case 's', 'w':
			return today.AddDate(0, 0, 7*n), true
		case 'm':
			return plusMonths(today, n), true
		default:
			return plusYears(today, n), true
		}
	}
	if m := iso.FindStringSubmatch(v); m != nil {
		return dateOrNot(atoi(m[1]), atoi(m[2]), atoi(m[3]), today.Location())
	}
	if m := dayMonth.FindStringSubmatch(v); m != nil {
		day, month := atoi(m[1]), atoi(m[2])
		if m[3] != "" {
			year := atoi(m[3])
			if year < 100 {
				year += 2000
			}
			return dateOrNot(year, month, day, today.Location())
		}
		d, ok := dateOrNot(today.Year(), month, day, today.Location())
		if !ok {
			return time.Time{}, false
		}
		if d.Before(today) {
			return dateOrNot(today.Year()+1, month, day, today.Location())
		}
		return d, true
	}
	return time.Time{}, false
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// next es el próximo día de la semana estrictamente posterior a today.
func next(today time.Time, day time.Weekday) time.Time {
	diff := (int(day) - int(today.Weekday()) + 7) % 7
	if diff == 0 {
		diff = 7
	}
	return today.AddDate(0, 0, diff)
}

func dateOrNot(y, m, d int, loc *time.Location) (time.Time, bool) {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, loc)
	if t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return time.Time{}, false
	}
	return t, true
}

// plusMonths ajusta al último día del mes, como kotlinx-datetime.
func plusMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
	d := t.Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, t.Location())
}

func plusYears(t time.Time, n int) time.Time { return plusMonths(t, 12*n) }

var (
	timeColon = regexp.MustCompile(`^(\d{1,2})[:h](\d{2})$`)
	timeHour  = regexp.MustCompile(`^(\d{1,2})\s*(h|am|pm)$`)
	timeAmPm  = regexp.MustCompile(`^(\d{1,2}):(\d{2})\s*(am|pm)$`)
)

func parseTime(value string) (time.Time, bool) {
	v := normalize(value)
	if m := timeAmPm.FindStringSubmatch(v); m != nil {
		return clock(to24(atoi(m[1]), m[3]), atoi(m[2]))
	}
	if m := timeColon.FindStringSubmatch(v); m != nil {
		return clock(atoi(m[1]), atoi(m[2]))
	}
	if m := timeHour.FindStringSubmatch(v); m != nil {
		h := atoi(m[1])
		if m[2] != "h" {
			h = to24(h, m[2])
		}
		return clock(h, 0)
	}
	return time.Time{}, false
}

func to24(h int, suffix string) int {
	switch {
	case h == 12 && suffix == "am":
		return 0
	case h == 12:
		return 12
	case suffix == "pm":
		return h + 12
	}
	return h
}

func clock(h, m int) (time.Time, bool) {
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return time.Time{}, false
	}
	return time.Date(2000, 1, 1, h, m, 0, 0, time.UTC), true
}

var repeatInterval = regexp.MustCompile(`^(?:cada-?)?(\d{1,3})\s*(d|dias?|days?|s|w|semanas?|weeks?|m|meses|mes|months?|a|y|anos?|years?)$`)

var rruleDay = map[time.Weekday]string{
	time.Monday: "MO", time.Tuesday: "TU", time.Wednesday: "WE", time.Thursday: "TH",
	time.Friday: "FR", time.Saturday: "SA", time.Sunday: "SU",
}

func parseRecurrence(value string) (string, bool) {
	v := normalize(value)
	switch v {
	case "diaria", "diario", "dia", "daily", "day":
		return "FREQ=DAILY", true
	case "semanal", "semana", "weekly", "week":
		return "FREQ=WEEKLY", true
	case "mensual", "mes", "monthly", "month":
		return "FREQ=MONTHLY", true
	case "anual", "ano", "yearly", "year":
		return "FREQ=YEARLY", true
	case "laborables", "laborable", "weekdays":
		return "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", true
	}
	_, single := weekdays[v]
	if names := strings.Split(v, ","); len(names) > 1 || single {
		seen := map[time.Weekday]bool{}
		for _, n := range names {
			d, ok := weekdays[n]
			if !ok {
				return "", false
			}
			seen[d] = true
		}
		var days []string
		// Orden lunes..domingo, como DayOfWeek en DavTasks.
		for _, d := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday} {
			if seen[d] {
				days = append(days, rruleDay[d])
			}
		}
		return "FREQ=WEEKLY;BYDAY=" + strings.Join(days, ","), true
	}
	if m := repeatInterval.FindStringSubmatch(v); m != nil {
		n := atoi(m[1])
		if n <= 0 {
			return "", false
		}
		freq := map[byte]string{'d': "DAILY", 's': "WEEKLY", 'w': "WEEKLY", 'm': "MONTHLY", 'a': "YEARLY", 'y': "YEARLY"}[m[2][0]]
		if n > 1 {
			return "FREQ=" + freq + ";INTERVAL=" + strconv.Itoa(n), true
		}
		return "FREQ=" + freq, true
	}
	return "", false
}

var bullet = regexp.MustCompile(`^(?:[-•–·]\s+|\*\s+|\d{1,3}[.)]\s+|\[[ xX]?]\s*)`)

// SplitLines divide el texto en una tarea por línea, sin viñetas ni líneas vacías.
func SplitLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		for i := 0; i < 2; i++ {
			line = strings.TrimSpace(bullet.ReplaceAllString(line, ""))
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}
