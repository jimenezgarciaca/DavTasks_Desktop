package events

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/alarms"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
)

// Store es lo que el servicio necesita del servidor.
type Store interface {
	QueryRange(ctx context.Context, collection, component string, start, end time.Time) ([]dav.Object, int, error)
	Get(ctx context.Context, path string) (*dav.Object, error)
	Put(ctx context.Context, path string, cal *ical.Calendar, etag string) (*dav.Object, error)
	Delete(ctx context.Context, path, etag string) error
}

// ErrChanged se devuelve cuando el evento cambió en el servidor entre la
// lectura y el guardado.
var ErrChanged = errors.New("el evento había cambiado en el servidor; se ha recargado: revíselo y repita el cambio")

// ErrGone se devuelve cuando el evento ya no existe en el servidor.
var ErrGone = errors.New("el evento ya no existe en el servidor")

// MaxRange es el intervalo máximo que se consulta de una vez.
const MaxRange = 400 * 24 * time.Hour

type item struct {
	calendar string
	obj      dav.Object
}

// Service guarda en memoria los recursos leídos y escribe con If-Match.
type Service struct {
	mu    sync.Mutex
	store Store
	loc   func() *time.Location
	now   func() time.Time
	items map[string]*item
	me    string // correo del usuario en el servidor; vacío si no tiene
}

// SetAddress indica el correo con el que el servidor envía las invitaciones.
func (s *Service) SetAddress(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.me = email
}

// NewService crea el servicio. loc da la zona horaria local en cada momento.
func NewService(store Store, loc func() *time.Location) *Service {
	return &Service{store: store, loc: loc, now: time.Now, items: map[string]*item{}}
}

// Load devuelve las ocurrencias de los calendarios en [from, to).
func (s *Service) Load(ctx context.Context, calendars []string, from, to time.Time) ([]Event, int, error) {
	if !to.After(from) || to.Sub(from) > MaxRange {
		return nil, 0, errors.New("intervalo de fechas no válido")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	loc := s.loc()
	out := []Event{}
	skipped := 0
	for _, c := range calendars {
		objs, sk, err := s.store.QueryRange(ctx, c, ical.CompEvent, from, to)
		if err != nil {
			return nil, 0, err
		}
		skipped += sk
		for _, o := range objs {
			evs, err := Expand(o.Path, c, o.Cal, from, to, loc)
			if err != nil {
				skipped++
				continue
			}
			s.items[o.Path] = &item{calendar: c, obj: o}
			if invited(o.Cal, s.me) {
				for i := range evs {
					evs[i].Invited = true
				}
			}
			out = append(out, evs...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, skipped, nil
}

func (s *Service) refresh(ctx context.Context, href string, it *item) error {
	o, err := s.store.Get(ctx, href)
	if errors.Is(err, dav.ErrNotFound) {
		delete(s.items, href)
		return ErrGone
	}
	if err != nil {
		return err
	}
	it.obj = *o
	return ErrChanged
}

func (s *Service) put(ctx context.Context, href string, it *item, cal *ical.Calendar) error {
	ensureTimezones(cal, s.now().Year())
	o, err := s.store.Put(ctx, href, cal, it.obj.ETag)
	switch {
	case errors.Is(err, dav.ErrConflict):
		return s.refresh(ctx, href, it)
	case errors.Is(err, dav.ErrNotFound):
		delete(s.items, href)
		return ErrGone
	case err != nil:
		return err
	}
	it.obj = *o
	return nil
}

// clone copia el recurso de la caché para modificarlo sin tocarla si falla.
func clone(cal *ical.Calendar, now time.Time) (*ical.Calendar, error) {
	if cal.Props.Get(ical.PropProductID) == nil {
		cal.Props.SetText(ical.PropProductID, prodID)
	}
	if cal.Props.Get(ical.PropVersion) == nil {
		cal.Props.SetText(ical.PropVersion, "2.0")
	}
	for _, c := range cal.Children {
		if c.Name == ical.CompEvent && c.Props.Get(ical.PropDateTimeStamp) == nil {
			c.Props.SetDateTime(ical.PropDateTimeStamp, now.UTC())
		}
	}
	return encodeDecode(cal)
}

// Save crea el evento (Href vacío) o guarda los cambios. Si cambia de
// calendario (solo al editar la serie), lo crea en el nuevo y lo borra del
// anterior con el mismo UID.
func (s *Service) Save(ctx context.Context, e Edit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc, now := s.loc(), s.now()
	if e.Href == "" {
		cal, uid, err := NewCalendar(e, loc, now)
		if err != nil {
			return err
		}
		if e.Guests != nil {
			if err := setGuests(cal, *e.Guests, s.me); err != nil {
				return err
			}
		}
		href := dav.ObjectPath(e.Calendar, uid)
		it := &item{calendar: e.Calendar}
		if err := s.put(ctx, href, it, cal); err != nil {
			return err
		}
		s.items[href] = it
		return nil
	}
	it, ok := s.items[e.Href]
	if !ok {
		return ErrGone
	}
	if invited(it.obj.Cal, s.me) {
		return ErrInvited
	}
	cal, err := clone(it.obj.Cal, now)
	if err != nil {
		return err
	}
	if err := ApplyEdit(cal, e, loc, now); err != nil {
		return err
	}
	// Los invitados son de toda la serie: con una ocurrencia no cambian.
	if e.Guests != nil && e.Scope != "occurrence" {
		if err := setGuests(cal, *e.Guests, s.me); err != nil {
			return err
		}
	}
	if e.Calendar == "" || e.Calendar == it.calendar || e.Scope == "occurrence" {
		return s.put(ctx, e.Href, it, cal)
	}
	// Cambiar de calendario es crear y borrar: el servidor enviaría a los
	// invitados una cancelación del evento que sigue en pie.
	if hasGuests(it.obj.Cal) || hasGuests(cal) {
		return errors.New("un evento con invitados no se puede cambiar de calendario")
	}
	master, overrides := split(cal)
	if master == nil && len(overrides) > 0 {
		master = overrides[0]
	}
	if master == nil {
		return errors.New("evento sin UID")
	}
	newHref := dav.ObjectPath(e.Calendar, text(master, ical.PropUID))
	moved := &item{calendar: e.Calendar}
	if err := s.put(ctx, newHref, moved, cal); err != nil {
		if errors.Is(err, ErrChanged) {
			return errors.New("ya existe un evento con el mismo UID en ese calendario")
		}
		return err
	}
	s.items[newHref] = moved
	if err := s.store.Delete(ctx, e.Href, it.obj.ETag); err != nil {
		if errors.Is(err, dav.ErrConflict) {
			return errors.New("el evento se ha copiado al otro calendario, pero el original había cambiado y no se ha borrado")
		}
		return err
	}
	delete(s.items, e.Href)
	return nil
}

// Delete borra la serie entera (scope "series" o vacío) o una ocurrencia.
func (s *Service) Delete(ctx context.Context, href, scope, recurrenceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[href]
	if !ok {
		return ErrGone
	}
	if scope == "occurrence" && recurrenceID != "" {
		if invited(it.obj.Cal, s.me) {
			return ErrInvited
		}
		now := s.now()
		cal, err := clone(it.obj.Cal, now)
		if err != nil {
			return err
		}
		if err := DeleteOccurrence(cal, recurrenceID, s.loc(), now); err != nil {
			return err
		}
		return s.put(ctx, href, it, cal)
	}
	err := s.store.Delete(ctx, href, it.obj.ETag)
	if errors.Is(err, dav.ErrConflict) {
		return s.refresh(ctx, href, it)
	}
	if err != nil {
		return err
	}
	delete(s.items, href)
	return nil
}

// Alarms lee del servidor los eventos que pueden avisar en (from, to] y
// devuelve sus avisos.
func (s *Service) Alarms(ctx context.Context, calendars []string, from, to time.Time) ([]alarms.Alarm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc := s.loc()
	var out []alarms.Alarm
	// Intervalo por días enteros: no cambia en cada lectura periódica, así que
	// mientras el calendario no cambie el servidor no vuelve a enviarlo.
	day := func(t time.Time) time.Time {
		t = t.In(loc)
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	}
	qFrom, qTo := day(from).AddDate(0, 0, -1), day(to).AddDate(0, 0, 9)
	for _, c := range calendars {
		objs, _, err := s.store.QueryRange(ctx, c, ical.CompEvent, qFrom, qTo)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			s.items[o.Path] = &item{calendar: c, obj: o}
			out = append(out, Alarms(o.Path, o.Cal, from, to, loc)...)
		}
	}
	return out, nil
}
