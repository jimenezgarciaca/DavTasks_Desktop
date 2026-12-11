package tasks

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
)

// memStore es un servidor en memoria con ETag y control de concurrencia.
type memStore struct {
	objs map[string]dav.Object
	n    int
}

func newMem() *memStore { return &memStore{objs: map[string]dav.Object{}} }

func (m *memStore) etag() string { m.n++; return "e" + strconv.Itoa(m.n) }

func (m *memStore) Query(_ context.Context, col, _ string) ([]dav.Object, int, error) {
	var out []dav.Object
	for p, o := range m.objs {
		if strings.HasPrefix(p, col) {
			c, _ := Clone(o.Cal, time.Now())
			out = append(out, dav.Object{Path: p, ETag: o.ETag, Cal: c})
		}
	}
	return out, 0, nil
}

func (m *memStore) Get(_ context.Context, p string) (*dav.Object, error) {
	o, ok := m.objs[p]
	if !ok {
		return nil, dav.ErrNotFound
	}
	c, _ := Clone(o.Cal, time.Now())
	return &dav.Object{Path: p, ETag: o.ETag, Cal: c}, nil
}

func (m *memStore) Put(_ context.Context, p string, cal *ical.Calendar, etag string) (*dav.Object, error) {
	cur, exists := m.objs[p]
	if (etag == "" && exists) || (etag != "" && (!exists || cur.ETag != etag)) {
		return nil, dav.ErrConflict
	}
	c, _ := Clone(cal, time.Now())
	o := dav.Object{Path: p, ETag: m.etag(), Cal: c}
	m.objs[p] = o
	return &o, nil
}

func (m *memStore) Delete(_ context.Context, p, etag string) error {
	cur, ok := m.objs[p]
	if !ok {
		return nil
	}
	if etag != "" && cur.ETag != etag {
		return dav.ErrConflict
	}
	delete(m.objs, p)
	return nil
}

func newService(m *memStore) *Service {
	s := NewService(m, func() *time.Location { return madrid })
	s.now = func() time.Time { return time.Date(2026, 12, 11, 16, 0, 0, 0, madrid) }
	return s
}

const lista = "/dav/calendars/u/tareas/"

func TestToggleConflictDoesNotAdvanceTwice(t *testing.T) {
	m := newMem()
	m.objs[lista+"a.ics"] = dav.Object{Path: lista + "a.ics", ETag: "e0", Cal: decode(t, davtasks)}
	s := newService(m)
	ctx := context.Background()
	if _, _, err := s.Load(ctx, lista); err != nil {
		t.Fatal(err)
	}
	// Otro dispositivo completa la tarea antes que nosotros.
	other, _ := Clone(m.objs[lista+"a.ics"].Cal, time.Now())
	if _, err := ApplyToggle(other, madrid, s.now()); err != nil {
		t.Fatal(err)
	}
	m.objs[lista+"a.ics"] = dav.Object{Path: lista + "a.ics", ETag: "otro", Cal: other}

	if _, err := s.Toggle(ctx, lista+"a.ics"); !errors.Is(err, ErrChanged) {
		t.Fatalf("debe avisar del cambio, no adelantar otra vez: %v", err)
	}
	task, _ := FromCalendar("", "", m.objs[lista+"a.ics"].Cal, madrid)
	if task.Due.Date != "2026-12-14" {
		t.Fatalf("en el servidor debe quedar un solo adelanto: %v", task.Due)
	}
	// Tras recargar, ya se puede completar con la versión nueva.
	if res, err := s.Toggle(ctx, lista+"a.ics"); err != nil || !res.Advanced {
		t.Fatalf("segundo intento: %+v, %v", res, err)
	}
}

func TestCreateMoveAndDeleteWithChildren(t *testing.T) {
	m := newMem()
	s := newService(m)
	ctx := context.Background()
	parent, err := s.Save(ctx, Task{List: lista, Title: "Padre"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.Save(ctx, Task{List: lista, Title: "Hija", Parent: parent.UID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, Task{List: lista, Title: "Nieta", Parent: child.UID}); err != nil {
		t.Fatal(err)
	}
	other := "/dav/calendars/u/otra/"
	moved := parent
	moved.List = other
	moved, err = s.Save(ctx, moved)
	if err != nil || !strings.HasPrefix(moved.Href, other) || moved.UID != parent.UID {
		t.Fatalf("mover: %+v, %v", moved, err)
	}
	if _, ok := m.objs[parent.Href]; ok {
		t.Fatal("la tarea movida debe desaparecer de la lista anterior")
	}
	n, err := s.Delete(ctx, child.Href)
	if err != nil || n != 2 {
		t.Fatalf("borrar con subtarea: %d, %v", n, err)
	}
	if len(m.objs) != 1 {
		t.Fatalf("debe quedar solo la tarea movida: %d", len(m.objs))
	}
}

func TestSaveConflictReloads(t *testing.T) {
	m := newMem()
	m.objs[lista+"a.ics"] = dav.Object{Path: lista + "a.ics", ETag: "e0", Cal: decode(t, davtasks)}
	s := newService(m)
	ctx := context.Background()
	ts, _, _ := s.Load(ctx, lista)
	m.objs[lista+"a.ics"] = dav.Object{Path: lista + "a.ics", ETag: "cambiado", Cal: decode(t, davtasks)}
	edited := ts[0]
	edited.Title = "Nuevo"
	if _, err := s.Save(ctx, edited); !errors.Is(err, ErrChanged) {
		t.Fatal("debe dar conflicto:", err)
	}
	if _, err := s.Save(ctx, edited); err != nil {
		t.Fatal("tras recargar, el segundo intento debe funcionar:", err)
	}
}

func TestSort(t *testing.T) {
	ts := []Task{
		{Title: "c", Completed: true},
		{Title: "sin fecha"},
		{Title: "b", Due: DateValue{Date: "2026-12-12"}, Priority: 9},
		{Title: "a", Due: DateValue{Date: "2026-12-12"}, Priority: 1},
		{Title: "antes", Due: DateValue{Date: "2026-12-01"}},
	}
	Sort(ts)
	var got []string
	for _, x := range ts {
		got = append(got, x.Title)
	}
	if strings.Join(got, ",") != "antes,a,b,sin fecha,c" {
		t.Fatalf("orden %v", got)
	}
}
