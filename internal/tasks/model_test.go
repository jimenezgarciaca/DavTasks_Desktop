package tasks

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

var madrid, _ = time.LoadLocation("Europe/Madrid")

// VTODO como lo escribe DavTasks, con datos inventados.
const davtasks = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:+//IDN tasks.org//android-151600//EN\r\n" +
	"BEGIN:VTODO\r\nDTSTAMP:20261201T100000Z\r\nUID:11111111-2222-3333-4444-555555555555\r\n" +
	"CREATED:20261201T100000Z\r\nLAST-MODIFIED:20261201T100000Z\r\nSUMMARY:Regar plantas\r\n" +
	"DESCRIPTION:Las del balcón\\, también\r\nPRIORITY:3\r\nDUE;VALUE=DATE:20261127\r\nDTSTART;VALUE=DATE:20261126\r\n" +
	"RRULE:FREQ=DAILY;INTERVAL=3\r\nX-DAVTASKS-REPEAT-FROM:COMPLETION\r\nCATEGORIES:casa,plantas\r\n" +
	"RELATED-TO;RELTYPE=PARENT:padre-uid\r\nRELATED-TO;RELTYPE=SIBLING:hermana-uid\r\nX-APPLE-SORT-ORDER:12\r\n" +
	"X-CLIENTE-RARO;PARAM=x:conservar\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:Aviso\r\nTRIGGER;RELATED=END:-PT15M\r\nEND:VALARM\r\n" +
	"END:VTODO\r\nEND:VCALENDAR\r\n"

func decode(t *testing.T, s string) *ical.Calendar {
	t.Helper()
	cal, err := ical.NewDecoder(strings.NewReader(s)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func encode(t *testing.T, cal *ical.Calendar) string {
	t.Helper()
	var b bytes.Buffer
	if err := ical.NewEncoder(&b).Encode(cal); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestFromCalendar(t *testing.T) {
	task, err := FromCalendar("/l/a.ics", "/l/", decode(t, davtasks), madrid)
	if err != nil {
		t.Fatal(err)
	}
	if task.Title != "Regar plantas" || task.Notes != "Las del balcón, también" || task.Priority != 3 ||
		task.Due != (DateValue{Date: "2026-11-27"}) || task.Start != (DateValue{Date: "2026-11-26"}) ||
		task.RRule != "FREQ=DAILY;INTERVAL=3" || task.RepeatFrom != "completion" ||
		strings.Join(task.Tags, ",") != "casa,plantas" || task.Parent != "padre-uid" ||
		task.Order == nil || *task.Order != 12 || task.Completed {
		t.Fatalf("lectura incorrecta: %+v", task)
	}
}

func TestEditPreservesUnknownProperties(t *testing.T) {
	cal := decode(t, davtasks)
	task, _ := FromCalendar("", "", cal, madrid)
	task.Title = "Regar todas las plantas"
	task.Priority = 1 // misma clase que 3: se conserva el 3
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, madrid)
	if err := ApplyEdits(cal, task, madrid, now); err != nil {
		t.Fatal(err)
	}
	out := encode(t, cal)
	for _, want := range []string{"SUMMARY:Regar todas las plantas", "PRIORITY:3", "X-CLIENTE-RARO;PARAM=x:conservar",
		"BEGIN:VALARM", "TRIGGER;RELATED=END:-PT15M", "RELATED-TO;RELTYPE=SIBLING:hermana-uid", "X-APPLE-SORT-ORDER:12",
		"DUE;VALUE=DATE:20261127", "X-DAVTASKS-REPEAT-FROM:COMPLETION", "LAST-MODIFIED:20261211T090000Z"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
}

func TestRepeatFromOnlyWithRule(t *testing.T) {
	cal := decode(t, davtasks)
	task, _ := FromCalendar("", "", cal, madrid)
	task.RRule = ""
	if err := ApplyEdits(cal, task, madrid, time.Now()); err != nil {
		t.Fatal(err)
	}
	if out := encode(t, cal); strings.Contains(out, "X-DAVTASKS-REPEAT-FROM") || strings.Contains(out, "RRULE") {
		t.Fatalf("sin repetición no debe quedar RRULE ni X-DAVTASKS-REPEAT-FROM:\n%s", out)
	}
}

func TestToggleRepeatingFromCompletion(t *testing.T) {
	cal := decode(t, davtasks)
	now := time.Date(2026, 12, 11, 16, 0, 0, 0, madrid)
	res, err := ApplyToggle(cal, madrid, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Completed || !res.Advanced || res.NewDue != "2026-12-14" {
		t.Fatalf("resultado %+v, quiero adelantada al 2026-12-14", res)
	}
	task, _ := FromCalendar("", "", cal, madrid)
	if task.Due.Date != "2026-12-14" || task.Start.Date != "2026-12-13" || task.Completed {
		t.Fatalf("tras completar: vence %v, empieza %v, completada %v", task.Due, task.Start, task.Completed)
	}
}

func TestToggleCountAndFinal(t *testing.T) {
	src := strings.Replace(davtasks, "RRULE:FREQ=DAILY;INTERVAL=3", "RRULE:FREQ=WEEKLY;COUNT=2", 1)
	src = strings.Replace(src, "X-DAVTASKS-REPEAT-FROM:COMPLETION\r\n", "", 1)
	cal := decode(t, src)
	now := time.Date(2026, 12, 11, 16, 0, 0, 0, madrid)
	res, err := ApplyToggle(cal, madrid, now)
	if err != nil || !res.Advanced || res.NewDue != "2026-12-04" {
		t.Fatalf("primera vez: %+v, %v (desde el vencimiento: 27 nov + 1 semana)", res, err)
	}
	if !strings.Contains(encode(t, cal), "RRULE:FREQ=WEEKLY;COUNT=1") {
		t.Fatal("COUNT debe pasar a 1")
	}
	res, err = ApplyToggle(cal, madrid, now)
	if err != nil || !res.Completed {
		t.Fatalf("con COUNT=1 debe completarse: %+v, %v", res, err)
	}
	out := encode(t, cal)
	for _, want := range []string{"STATUS:COMPLETED", "PERCENT-COMPLETE:100", "COMPLETED:20261211T150000Z"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q", want)
		}
	}
	if _, err := ApplyToggle(cal, madrid, now); err != nil {
		t.Fatal(err)
	}
	if out := encode(t, cal); strings.Contains(out, "STATUS:") || strings.Contains(out, "COMPLETED:") {
		t.Fatalf("al reabrir no debe quedar STATUS ni COMPLETED:\n%s", out)
	}
}

func TestNewCalendarWithTimeWritesUTC(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, madrid)
	cal, err := NewCalendar(Task{Title: "Llamar", Due: DateValue{Date: "2026-12-12", Time: "17:30"},
		Start: DateValue{Date: "2026-12-12"}, Priority: PriorityMedium, Tags: []string{"trabajo"}, Parent: "p1"}, madrid, now)
	if err != nil {
		t.Fatal(err)
	}
	out := encode(t, cal)
	for _, want := range []string{"BEGIN:VTODO", "SUMMARY:Llamar", "DUE:20261212T163000Z", "DTSTART:20261211T230000Z",
		"PRIORITY:5", "CATEGORIES:trabajo", "RELATED-TO;RELTYPE=PARENT:p1", "PRODID:-//jimenezgarciaca//DavTasks Desktop//ES"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
}

func TestReadDateTZIDAndUnknownTZID(t *testing.T) {
	src := strings.Replace(davtasks, "DUE;VALUE=DATE:20261127", "DUE;TZID=Europe/Madrid:20261127T093000", 1)
	src = strings.Replace(src, "DTSTART;VALUE=DATE:20261126", "DTSTART;TZID=Hora estándar inventada:20261126T080000", 1)
	task, _ := FromCalendar("", "", decode(t, src), madrid)
	if task.Due != (DateValue{Date: "2026-11-27", Time: "09:30"}) || task.Start != (DateValue{Date: "2026-11-26", Time: "08:00"}) {
		t.Fatalf("due %v start %v", task.Due, task.Start)
	}
}

func TestValidate(t *testing.T) {
	if Validate(Task{Title: " "}, madrid) == nil {
		t.Error("título vacío")
	}
	if Validate(Task{Title: "x", RRule: "FREQ=NUNCA"}, madrid) == nil {
		t.Error("regla inválida")
	}
	if Validate(Task{Title: "x", Due: DateValue{Date: "2026-02-30"}}, madrid) == nil {
		t.Error("fecha inválida")
	}
}

func TestCloneAddsMissingStamp(t *testing.T) {
	src := strings.Replace(davtasks, "DTSTAMP:20261201T100000Z\r\n", "", 1)
	cal, err := Clone(decode(t, src), time.Now())
	if err != nil || Master(cal).Props.Get(ical.PropDateTimeStamp) == nil {
		t.Fatal("Clone debe añadir DTSTAMP:", err)
	}
}
