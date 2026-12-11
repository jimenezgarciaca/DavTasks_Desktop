package notify

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/alarms"
)

type harness struct {
	s     *Scheduler
	now   time.Time
	list  []alarms.Alarm
	fail  bool
	loads int
	sent  []Notice
}

func newHarness(t *testing.T, dir string) *harness {
	h := &harness{now: time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)}
	src := func(_ context.Context, from, to time.Time) ([]alarms.Alarm, error) {
		h.loads++
		if h.fail {
			return nil, errors.New("sin red")
		}
		return h.list, nil
	}
	sum := func(now time.Time) (Notice, bool) { return Notice{ID: "resumen", Title: "Tareas para hoy: 2"}, true }
	h.s = New(dir, src, sum, func(n Notice) error { h.sent = append(h.sent, n); return nil })
	h.s.now = func() time.Time { return h.now }
	return h
}

func (h *harness) step(d time.Duration) { h.now = h.now.Add(d); h.s.Step(context.Background()) }

func titles(ns []Notice) string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Title)
	}
	return strings.Join(out, ",")
}

func TestFiresOnceAndSummaryAtNine(t *testing.T) {
	h := newHarness(t, t.TempDir())
	h.list = []alarms.Alarm{
		{Key: "a", At: h.now.Add(90 * time.Second), Title: "A"},
		{Key: "b", At: h.now.Add(30 * time.Minute), Title: "B"},
	}
	h.step(0)
	if len(h.sent) != 0 {
		t.Fatalf("nada todavía: %v", titles(h.sent))
	}
	h.step(time.Minute)
	h.step(time.Minute)
	if titles(h.sent) != "A" {
		t.Fatalf("A una vez: %v", titles(h.sent))
	}
	h.step(time.Minute)
	if titles(h.sent) != "A" {
		t.Fatal("no debe repetir")
	}
	h.now = h.now.Add(59 * time.Minute) // 9:02
	h.step(0)
	if titles(h.sent) != "A,B,Tareas para hoy: 2" {
		t.Fatalf("B y el resumen: %v", titles(h.sent))
	}
	h.step(time.Minute)
	if len(h.sent) != 3 {
		t.Fatal("el resumen solo una vez al día")
	}
}

func TestGroupsAndPersists(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, dir)
	h.step(0)
	for _, k := range []string{"1", "2", "3", "4", "5"} {
		h.list = append(h.list, alarms.Alarm{Key: k, At: h.now.Add(30 * time.Second), Title: "T" + k})
	}
	h.s.RequestRefresh()
	h.step(time.Minute)
	if len(h.sent) != 1 || h.sent[0].Title != "5 avisos" || !strings.Contains(h.sent[0].Body, "y 2 más") {
		t.Fatalf("%+v", h.sent)
	}
	b, _ := os.ReadFile(dir + "/" + fileName)
	if strings.Contains(string(b), "T1") {
		t.Fatalf("el estado no debe guardar títulos: %s", b)
	}
	// Al reiniciar, lo ya avisado antes de la última comprobación no se repite.
	h2 := newHarness(t, dir)
	h2.now = h.now
	h2.list = h.list
	h2.step(time.Minute)
	if len(h2.sent) != 0 {
		t.Fatalf("repetido tras reiniciar: %v", titles(h2.sent))
	}
}

func TestDisabledAndOffline(t *testing.T) {
	h := newHarness(t, t.TempDir())
	h.s.SetEnabled(false)
	h.list = []alarms.Alarm{{Key: "a", At: h.now.Add(30 * time.Second), Title: "A"}}
	h.step(time.Minute)
	h.s.SetEnabled(true)
	h.step(time.Minute)
	if len(h.sent) != 0 {
		t.Fatal("desactivado no avisa, ni después")
	}
	// Sin red se usan las alarmas ya leídas y se reintenta.
	h.list = append(h.list, alarms.Alarm{Key: "b", At: h.now.Add(90 * time.Second), Title: "B"})
	h.s.RequestRefresh()
	h.step(0)
	h.fail = true
	h.s.RequestRefresh()
	loads := h.loads
	h.step(2 * time.Minute)
	h.step(time.Minute)
	if titles(h.sent) != "B" || h.loads < loads+2 {
		t.Fatalf("%v cargas=%d", titles(h.sent), h.loads-loads)
	}
}

func TestMissedLimitedToAnHour(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, dir)
	h.step(0)
	// La app estuvo cerrada tres horas.
	h2 := newHarness(t, dir)
	h2.now = h.now.Add(3 * time.Hour)
	h2.list = []alarms.Alarm{
		{Key: "viejo", At: h.now.Add(time.Hour), Title: "Viejo"},
		{Key: "reciente", At: h2.now.Add(-20 * time.Minute), Title: "Reciente"},
	}
	h2.step(0)
	if !strings.Contains(titles(h2.sent), "Reciente") || strings.Contains(titles(h2.sent), "Viejo") {
		t.Fatalf("%v", titles(h2.sent))
	}
}
