package events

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

type memStore struct {
	objs map[string]dav.Object
	n    int
}

func newMem() *memStore { return &memStore{objs: map[string]dav.Object{}} }

func (m *memStore) copy(cal *ical.Calendar) *ical.Calendar {
	c, err := encodeDecode(cal)
	if err != nil {
		panic(err)
	}
	return c
}

func (m *memStore) QueryRange(_ context.Context, col, _ string, _, _ time.Time) ([]dav.Object, int, error) {
	var out []dav.Object
	for p, o := range m.objs {
		if strings.HasPrefix(p, col) {
			out = append(out, dav.Object{Path: p, ETag: o.ETag, Cal: m.copy(o.Cal)})
		}
	}
	return out, 0, nil
}

func (m *memStore) Get(_ context.Context, p string) (*dav.Object, error) {
	o, ok := m.objs[p]
	if !ok {
		return nil, dav.ErrNotFound
	}
	return &dav.Object{Path: p, ETag: o.ETag, Cal: m.copy(o.Cal)}, nil
}

func (m *memStore) Put(_ context.Context, p string, cal *ical.Calendar, etag string) (*dav.Object, error) {
	cur, exists := m.objs[p]
	if (etag == "" && exists) || (etag != "" && (!exists || cur.ETag != etag)) {
		return nil, dav.ErrConflict
	}
	m.n++
	o := dav.Object{Path: p, ETag: "e" + strconv.Itoa(m.n), Cal: m.copy(cal)}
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

const (
	casa    = "/dav/calendars/u/casa/"
	trabajo = "/dav/calendars/u/trabajo/"
)

func newService(m *memStore) *Service {
	s := NewService(m, func() *time.Location { return madrid })
	s.now = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, madrid) }
	return s
}

func TestServiceConflictAndOccurrenceDelete(t *testing.T) {
	m := newMem()
	m.objs[casa+"a.ics"] = dav.Object{Path: casa + "a.ics", ETag: "e0", Cal: parse(t, weekly)}
	s := newService(m)
	ctx := context.Background()
	if _, _, err := s.Load(ctx, []string{casa}, day("2026-03-01"), day("2026-05-01")); err != nil {
		t.Fatal(err)
	}
	// Otro cliente modifica el evento.
	o := m.objs[casa+"a.ics"]
	o.ETag = "otro"
	m.objs[casa+"a.ics"] = o
	err := s.Delete(ctx, casa+"a.ics", "occurrence", "20260319T090000Z")
	if !errors.Is(err, ErrChanged) {
		t.Fatalf("se esperaba ErrChanged, hay %v", err)
	}
	// Tras recargar, el borrado de la ocurrencia funciona.
	if err := s.Delete(ctx, casa+"a.ics", "occurrence", "20260319T090000Z"); err != nil {
		t.Fatal(err)
	}
	evs, _, _ := s.Load(ctx, []string{casa}, day("2026-03-01"), day("2026-05-01"))
	if len(evs) != 3 {
		t.Fatalf("%v", starts(evs))
	}
}

func TestServiceCreateMoveDelete(t *testing.T) {
	m := newMem()
	s := newService(m)
	ctx := context.Background()
	if err := s.Save(ctx, Edit{Calendar: casa, Title: "Dentista", Start: "2026-03-10T09:30", End: "2026-03-10T10:00"}); err != nil {
		t.Fatal(err)
	}
	evs, _, _ := s.Load(ctx, []string{casa, trabajo}, day("2026-03-01"), day("2026-04-01"))
	if len(evs) != 1 || evs[0].Calendar != casa {
		t.Fatalf("%+v", evs)
	}
	e := evs[0]
	if err := s.Save(ctx, Edit{Href: e.Href, Calendar: trabajo, Title: e.Title, Start: e.Start, End: e.End}); err != nil {
		t.Fatal(err)
	}
	evs, _, _ = s.Load(ctx, []string{casa, trabajo}, day("2026-03-01"), day("2026-04-01"))
	if len(evs) != 1 || evs[0].Calendar != trabajo || evs[0].UID != e.UID || len(m.objs) != 1 {
		t.Fatalf("mover: %+v", evs)
	}
	if err := s.Delete(ctx, evs[0].Href, "series", ""); err != nil {
		t.Fatal(err)
	}
	if len(m.objs) != 0 {
		t.Fatal("no se ha borrado")
	}
}

func TestServiceRejectsHugeRange(t *testing.T) {
	s := newService(newMem())
	if _, _, err := s.Load(context.Background(), nil, day("2026-01-01"), day("2028-01-01")); err == nil {
		t.Fatal("se esperaba error")
	}
}
