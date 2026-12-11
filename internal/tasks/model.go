// Package tasks lee y escribe tareas (VTODO) igual que DavTasks: mismas
// propiedades, misma forma de completar las repetitivas y sin tocar lo que la
// app no modela (VALARM, X-*, propiedades desconocidas).
package tasks

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/recur"
)

// Propiedades propias de DavTasks y de otros clientes que DavTasks usa.
const (
	propRepeatFrom = "X-DAVTASKS-REPEAT-FROM"
	propSortOrder  = "X-APPLE-SORT-ORDER"
	propCollapsed  = "X-OC-HIDESUBTASKS"
	prodID         = "-//jimenezgarciaca//DavTasks Desktop//ES"
)

// Prioridades de iCalendar tal como las escribe DavTasks.
const (
	PriorityNone   = 0
	PriorityHigh   = 1
	PriorityMedium = 5
	PriorityLow    = 9
)

// DateValue es una fecha con hora opcional, en la zona local. Date vacío: sin fecha.
type DateValue struct {
	Date string `json:"date"` // AAAA-MM-DD
	Time string `json:"time"` // HH:MM o vacío
}

// IsZero indica que no hay fecha.
func (d DateValue) IsZero() bool { return d.Date == "" }

// Task es la tarea que ve la interfaz.
type Task struct {
	Href        string    `json:"href"`
	List        string    `json:"list"`
	UID         string    `json:"uid"`
	Title       string    `json:"title"`
	Notes       string    `json:"notes"`
	Priority    int       `json:"priority"`
	Completed   bool      `json:"completed"`
	CompletedAt string    `json:"completedAt"`
	Due         DateValue `json:"due"`
	Start       DateValue `json:"start"`
	RRule       string    `json:"rrule"`
	RepeatFrom  string    `json:"repeatFrom"` // "due" o "completion"
	Tags        []string  `json:"tags"`
	Parent      string    `json:"parent"`
	Order       *int64    `json:"order"`
	Collapsed   bool      `json:"collapsed"`
}

// PriorityClass agrupa los valores 1-9 en alta, media y baja como DavTasks.
func PriorityClass(p int) int {
	switch {
	case p >= 1 && p <= 4:
		return PriorityHigh
	case p == 5:
		return PriorityMedium
	case p >= 6 && p <= 9:
		return PriorityLow
	default:
		return PriorityNone
	}
}

// Master devuelve el VTODO principal del recurso (sin RECURRENCE-ID).
func Master(cal *ical.Calendar) *ical.Component {
	var first *ical.Component
	for _, c := range cal.Children {
		if c.Name != ical.CompToDo {
			continue
		}
		if first == nil {
			first = c
		}
		if c.Props.Get(ical.PropRecurrenceID) == nil {
			return c
		}
	}
	return first
}

// FromCalendar construye la tarea a partir del recurso.
func FromCalendar(href, list string, cal *ical.Calendar, loc *time.Location) (Task, error) {
	comp := Master(cal)
	if comp == nil {
		return Task{}, errors.New("el recurso no contiene ninguna tarea")
	}
	t := Task{Href: href, List: list, Tags: []string{}, RepeatFrom: "due"}
	t.UID = text(comp, ical.PropUID)
	t.Title = text(comp, ical.PropSummary)
	t.Notes = text(comp, ical.PropDescription)
	if p := comp.Props.Get(ical.PropPriority); p != nil {
		t.Priority, _ = strconv.Atoi(strings.TrimSpace(p.Value))
	}
	status := strings.ToUpper(text(comp, ical.PropStatus))
	completedProp := comp.Props.Get(ical.PropCompleted)
	t.Completed = status == "COMPLETED" || status == "CANCELLED" || completedProp != nil
	if completedProp != nil {
		if v, err := completedProp.DateTime(loc); err == nil {
			t.CompletedAt = v.In(loc).Format("2006-01-02 15:04")
		}
	}
	t.Due = readDate(comp.Props.Get(ical.PropDue), loc)
	t.Start = readDate(comp.Props.Get(ical.PropDateTimeStart), loc)
	if p := comp.Props.Get(ical.PropRecurrenceRule); p != nil {
		t.RRule = strings.TrimSpace(p.Value)
	}
	if strings.EqualFold(text(comp, propRepeatFrom), "COMPLETION") {
		t.RepeatFrom = "completion"
	}
	for _, p := range comp.Props.Values(ical.PropCategories) {
		p := p
		if list, err := p.TextList(); err == nil {
			for _, tag := range list {
				if tag = strings.TrimSpace(tag); tag != "" && !containsFold(t.Tags, tag) {
					t.Tags = append(t.Tags, tag)
				}
			}
		}
	}
	t.Parent = parentUID(comp)
	if p := comp.Props.Get(propSortOrder); p != nil {
		if n, err := strconv.ParseInt(strings.TrimSpace(p.Value), 10, 64); err == nil {
			t.Order = &n
		}
	}
	t.Collapsed = text(comp, propCollapsed) == "1"
	return t, nil
}

func text(comp *ical.Component, name string) string {
	p := comp.Props.Get(name)
	if p == nil {
		return ""
	}
	if s, err := p.Text(); err == nil {
		return s
	}
	return p.Value
}

func containsFold(list []string, v string) bool {
	for _, s := range list {
		if strings.EqualFold(s, v) {
			return true
		}
	}
	return false
}

func isParent(p ical.Prop) bool {
	rt := strings.ToUpper(p.Params.Get("RELTYPE"))
	return rt == "" || rt == "PARENT"
}

func parentUID(comp *ical.Component) string {
	for _, p := range comp.Props.Values(ical.PropRelatedTo) {
		if isParent(p) {
			return strings.TrimSpace(p.Value)
		}
	}
	return ""
}

// readDate lee DUE o DTSTART en la zona local. Un TZID desconocido se trata
// como hora local, en vez de perder la fecha.
func readDate(p *ical.Prop, loc *time.Location) DateValue {
	if p == nil || strings.TrimSpace(p.Value) == "" {
		return DateValue{}
	}
	v := strings.TrimSpace(p.Value)
	if p.ValueType() == ical.ValueDate || len(v) == 8 {
		if d, err := time.ParseInLocation("20060102", v[:8], loc); err == nil {
			return DateValue{Date: d.Format("2006-01-02")}
		}
		return DateValue{}
	}
	t, err := p.DateTime(loc)
	if err != nil {
		t, err = time.ParseInLocation("20060102T150405", strings.TrimSuffix(v, "Z"), loc)
		if err != nil {
			return DateValue{}
		}
	}
	t = t.In(loc)
	return DateValue{Date: t.Format("2006-01-02"), Time: t.Format("15:04")}
}

// toTime convierte un DateValue en un instante local. Sin hora, la medianoche.
func toTime(d DateValue, loc *time.Location) (time.Time, error) {
	if d.Time == "" {
		return time.ParseInLocation("2006-01-02", d.Date, loc)
	}
	return time.ParseInLocation("2006-01-02 15:04", d.Date+" "+d.Time, loc)
}

// toMillisLike reproduce el instante que guarda DavTasks: sin hora, las 12:00.
func toMillisLike(d DateValue, loc *time.Location) (time.Time, error) {
	t, err := toTime(d, loc)
	if err != nil || d.Time != "" {
		return t, err
	}
	return t.Add(12 * time.Hour), nil
}

func fromTime(t time.Time, hasTime bool, loc *time.Location) DateValue {
	t = t.In(loc)
	if !hasTime {
		return DateValue{Date: t.Format("2006-01-02")}
	}
	return DateValue{Date: t.Format("2006-01-02"), Time: t.Format("15:04")}
}

// Validate comprueba los datos de la interfaz antes de escribir.
func Validate(t Task, loc *time.Location) error {
	if strings.TrimSpace(t.Title) == "" {
		return errors.New("la tarea necesita un título")
	}
	for _, d := range []DateValue{t.Due, t.Start} {
		if d.IsZero() {
			if d.Time != "" {
				return errors.New("hay una hora sin fecha")
			}
			continue
		}
		if _, err := toTime(d, loc); err != nil {
			return errors.New("fecha u hora no válida")
		}
	}
	if t.RRule != "" {
		if _, err := recur.Parse(t.RRule, loc); err != nil {
			return errors.New("la regla de repetición no es válida")
		}
	}
	switch t.Priority {
	case PriorityNone, PriorityHigh, PriorityMedium, PriorityLow:
	default:
		if t.Priority < 0 || t.Priority > 9 {
			return errors.New("prioridad no válida")
		}
	}
	return nil
}

// writeDates escribe DUE y DTSTART como DavTasks: si ninguna lleva hora, ambas
// van como fecha; si alguna la lleva, ambas como fecha y hora (las fechas sin
// hora, a medianoche). DTSTART nunca queda después de DUE.
func writeDates(comp *ical.Component, due, start DateValue, loc *time.Location) error {
	allDay := due.Time == "" && start.Time == ""
	var dueT, startT time.Time
	var err error
	if !due.IsZero() {
		if dueT, err = toTime(due, loc); err != nil {
			return err
		}
	}
	if !start.IsZero() {
		if startT, err = toTime(start, loc); err != nil {
			return err
		}
		if !due.IsZero() && startT.After(dueT) {
			startT = dueT
		}
	}
	set := func(name string, t time.Time, present bool) {
		comp.Props.Del(name)
		if !present {
			return
		}
		p := ical.NewProp(name)
		if allDay {
			p.SetDate(t)
		} else {
			p.SetDateTime(t.UTC())
		}
		comp.Props.Set(p)
	}
	set(ical.PropDue, dueT, !due.IsZero())
	set(ical.PropDateTimeStart, startT, !start.IsZero())
	return nil
}

// setRaw escribe el valor tal cual, sin el parámetro VALUE que añade SetText a
// las propiedades que no son de texto (PRIORITY, STATUS, X-*).
func setRaw(comp *ical.Component, name, value string) {
	p := ical.NewProp(name)
	p.Value = value
	comp.Props.Set(p)
}

func setText(comp *ical.Component, name, value string) {
	if value == "" {
		comp.Props.Del(name)
		return
	}
	comp.Props.SetText(name, value)
}

func setParent(comp *ical.Component, uid string) {
	var keep []ical.Prop
	for _, p := range comp.Props.Values(ical.PropRelatedTo) {
		if !isParent(p) {
			keep = append(keep, p)
		}
	}
	comp.Props.Del(ical.PropRelatedTo)
	for i := range keep {
		comp.Props.Add(&keep[i])
	}
	if uid != "" {
		p := ical.NewProp(ical.PropRelatedTo)
		p.Params.Set("RELTYPE", "PARENT")
		p.Value = uid
		comp.Props.Add(p)
	}
}

func touch(comp *ical.Component, now time.Time) {
	stamp := now.UTC()
	comp.Props.SetDateTime(ical.PropDateTimeStamp, stamp)
	comp.Props.SetDateTime(ical.PropLastModified, stamp)
}

// ApplyEdits copia en el VTODO los campos que han cambiado respecto a la
// versión leída. Lo que no ha cambiado se queda tal cual, con su formato.
func ApplyEdits(cal *ical.Calendar, edited Task, loc *time.Location, now time.Time) error {
	if err := Validate(edited, loc); err != nil {
		return err
	}
	comp := Master(cal)
	if comp == nil {
		return errors.New("el recurso no contiene ninguna tarea")
	}
	cur, err := FromCalendar("", "", cal, loc)
	if err != nil {
		return err
	}
	if edited.Title != cur.Title {
		setText(comp, ical.PropSummary, strings.TrimSpace(edited.Title))
	}
	if edited.Notes != cur.Notes {
		setText(comp, ical.PropDescription, edited.Notes)
	}
	if PriorityClass(edited.Priority) != PriorityClass(cur.Priority) {
		if edited.Priority == PriorityNone {
			comp.Props.Del(ical.PropPriority)
		} else {
			setRaw(comp, ical.PropPriority, strconv.Itoa(edited.Priority))
		}
	}
	if edited.Due != cur.Due || edited.Start != cur.Start {
		if err := writeDates(comp, edited.Due, edited.Start, loc); err != nil {
			return err
		}
	}
	rrule := strings.TrimPrefix(strings.TrimSpace(edited.RRule), "RRULE:")
	if rrule != cur.RRule {
		comp.Props.Del(ical.PropRecurrenceRule)
		if rrule != "" {
			p := ical.NewProp(ical.PropRecurrenceRule)
			p.Value = rrule
			comp.Props.Set(p)
		}
	}
	// Como DavTasks: la propiedad solo existe en tareas repetitivas que repiten
	// desde la finalización.
	if rrule != "" && edited.RepeatFrom == "completion" {
		setRaw(comp, propRepeatFrom, "COMPLETION")
	} else {
		comp.Props.Del(propRepeatFrom)
	}
	if !sameTags(edited.Tags, cur.Tags) {
		comp.Props.Del(ical.PropCategories)
		if len(edited.Tags) > 0 {
			p := ical.NewProp(ical.PropCategories)
			p.SetTextList(cleanTags(edited.Tags))
			comp.Props.Set(p)
		}
	}
	if edited.Parent != cur.Parent {
		setParent(comp, edited.Parent)
	}
	if edited.Collapsed != cur.Collapsed {
		if edited.Collapsed {
			setRaw(comp, propCollapsed, "1")
		} else {
			comp.Props.Del(propCollapsed)
		}
	}
	touch(comp, now)
	return nil
}

func cleanTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		if t = strings.TrimSpace(t); t != "" && !containsFold(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func sameTags(a, b []string) bool {
	a, b = cleanTags(a), cleanTags(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var countRe = regexp.MustCompile(`(?i)(^|;)COUNT=(\d+)`)

// ToggleResult describe qué ha pasado al marcar una tarea.
type ToggleResult struct {
	Completed bool   `json:"completed"` // la tarea queda completada
	Advanced  bool   `json:"advanced"`  // repetitiva: se ha adelantado a la siguiente fecha
	NewDue    string `json:"newDue"`
}

// ApplyToggle completa o reabre la tarea como DavTasks. Una repetitiva no se
// completa: se adelanta a la siguiente fecha (desde el vencimiento o desde la
// finalización), se mueve el inicio lo mismo y se descuenta COUNT. Con COUNT=1
// o al acabar la serie, se completa.
func ApplyToggle(cal *ical.Calendar, loc *time.Location, now time.Time) (ToggleResult, error) {
	comp := Master(cal)
	if comp == nil {
		return ToggleResult{}, errors.New("el recurso no contiene ninguna tarea")
	}
	cur, err := FromCalendar("", "", cal, loc)
	if err != nil {
		return ToggleResult{}, err
	}
	now = now.In(loc)
	if cur.Completed {
		comp.Props.Del(ical.PropCompleted)
		comp.Props.Del(ical.PropStatus)
		comp.Props.Del(ical.PropPercentComplete)
		touch(comp, now)
		return ToggleResult{}, nil
	}
	if cur.RRule != "" {
		if res, done, err := advance(comp, cur, loc, now); err != nil || done {
			return res, err
		}
	}
	comp.Props.SetDateTime(ical.PropCompleted, now.UTC())
	setRaw(comp, ical.PropStatus, "COMPLETED")
	setRaw(comp, ical.PropPercentComplete, "100")
	touch(comp, now)
	return ToggleResult{Completed: true}, nil
}

// advance adelanta una tarea repetitiva. done es false si hay que completarla.
func advance(comp *ical.Component, cur Task, loc *time.Location, now time.Time) (ToggleResult, bool, error) {
	rule, err := recur.Parse(cur.RRule, loc)
	if err != nil {
		return ToggleResult{}, true, errors.New("la regla de repetición no es válida; corríjala antes de completar la tarea")
	}
	count := rule.Count()
	if count == 1 {
		return ToggleResult{}, false, nil
	}
	var due recur.Due
	if !cur.Due.IsZero() {
		t, err := toTime(cur.Due, loc)
		if err != nil {
			return ToggleResult{}, true, err
		}
		due = recur.Due{T: t, HasTime: cur.Due.Time != ""}
	}
	next, ok := recur.Next(rule, due, now, cur.RepeatFrom == "completion", now)
	if !ok {
		return ToggleResult{}, false, nil
	}
	newDue := fromTime(next.T, next.HasTime, loc)
	newStart := cur.Start
	if !cur.Start.IsZero() && !cur.Due.IsZero() {
		oldDueT, _ := toMillisLike(cur.Due, loc)
		newDueT, _ := toMillisLike(newDue, loc)
		startT, err := toMillisLike(cur.Start, loc)
		if err == nil {
			newStart = fromTime(startT.Add(newDueT.Sub(oldDueT)), cur.Start.Time != "", loc)
		}
	}
	if err := writeDates(comp, newDue, newStart, loc); err != nil {
		return ToggleResult{}, true, err
	}
	if count > 1 {
		p := comp.Props.Get(ical.PropRecurrenceRule)
		p.Value = countRe.ReplaceAllString(p.Value, "${1}COUNT="+strconv.Itoa(count-1))
	}
	comp.Props.Del(ical.PropCompleted)
	comp.Props.Del(ical.PropStatus)
	comp.Props.Del(ical.PropPercentComplete)
	touch(comp, now)
	label := newDue.Date
	if newDue.Time != "" {
		label += " " + newDue.Time
	}
	return ToggleResult{Advanced: true, NewDue: label}, true, nil
}

// NewCalendar crea el recurso de una tarea nueva.
func NewCalendar(t Task, loc *time.Location, now time.Time) (*ical.Calendar, error) {
	if err := Validate(t, loc); err != nil {
		return nil, err
	}
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropProductID, prodID)
	comp := ical.NewComponent(ical.CompToDo)
	if t.UID == "" {
		t.UID = NewUID()
	}
	comp.Props.SetText(ical.PropUID, t.UID)
	comp.Props.SetDateTime(ical.PropCreated, now.UTC())
	cal.Children = append(cal.Children, comp)
	// Se parte de una tarea con solo el título y se aplica el resto como edición.
	comp.Props.SetText(ical.PropSummary, strings.TrimSpace(t.Title))
	if err := ApplyEdits(cal, t, loc, now); err != nil {
		return nil, err
	}
	if t.Order != nil {
		setRaw(comp, propSortOrder, strconv.FormatInt(*t.Order, 10))
	}
	return cal, nil
}

// NewUID genera un identificador aleatorio con forma de UUID v4.
func NewUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Clone copia un recurso para modificarlo sin tocar la caché si el guardado
// falla. Antes completa lo que exige el formato y algunos clientes omiten
// (PRODID, VERSION, DTSTAMP), para que el recurso se pueda volver a escribir.
func Clone(cal *ical.Calendar, now time.Time) (*ical.Calendar, error) {
	if cal.Props.Get(ical.PropProductID) == nil {
		cal.Props.SetText(ical.PropProductID, prodID)
	}
	if cal.Props.Get(ical.PropVersion) == nil {
		cal.Props.SetText(ical.PropVersion, "2.0")
	}
	for _, c := range cal.Children {
		if (c.Name == ical.CompToDo || c.Name == ical.CompEvent) && c.Props.Get(ical.PropDateTimeStamp) == nil {
			c.Props.SetDateTime(ical.PropDateTimeStamp, now.UTC())
		}
	}
	var buf bytes.Buffer
	if err := ical.NewEncoder(&buf).Encode(cal); err != nil {
		return nil, err
	}
	return ical.NewDecoder(&buf).Decode()
}
