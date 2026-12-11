package tasks

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
)

// Store es lo que el servicio necesita del servidor.
type Store interface {
	Query(ctx context.Context, collection, component string) ([]dav.Object, int, error)
	Get(ctx context.Context, path string) (*dav.Object, error)
	Put(ctx context.Context, path string, cal *ical.Calendar, etag string) (*dav.Object, error)
	Delete(ctx context.Context, path, etag string) error
}

// ErrChanged se devuelve cuando la tarea cambió en el servidor entre la lectura
// y el guardado. La caché queda con la versión del servidor.
var ErrChanged = errors.New("la tarea había cambiado en el servidor (quizá desde el móvil); se ha recargado: revísela y repita el cambio")

// ErrGone se devuelve cuando la tarea ya no existe en el servidor.
var ErrGone = errors.New("la tarea ya no existe en el servidor")

type item struct {
	list string
	obj  dav.Object
}

// Service guarda en memoria las tareas leídas y las escribe con If-Match.
type Service struct {
	mu    sync.Mutex
	store Store
	loc   func() *time.Location
	now   func() time.Time
	items map[string]*item
}

// NewService crea el servicio. loc da la zona horaria local en cada momento.
func NewService(store Store, loc func() *time.Location) *Service {
	return &Service{store: store, loc: loc, now: time.Now, items: map[string]*item{}}
}

// Load descarga las tareas de una lista. skipped cuenta los recursos ilegibles.
func (s *Service) Load(ctx context.Context, list string) ([]Task, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	objs, skipped, err := s.store.Query(ctx, list, ical.CompToDo)
	if err != nil {
		return nil, 0, err
	}
	for href, it := range s.items {
		if it.list == list {
			delete(s.items, href)
		}
	}
	loc := s.loc()
	out := make([]Task, 0, len(objs))
	for _, o := range objs {
		t, err := FromCalendar(o.Path, list, o.Cal, loc)
		if err != nil {
			skipped++
			continue
		}
		s.items[o.Path] = &item{list: list, obj: o}
		out = append(out, t)
	}
	Sort(out)
	return out, skipped, nil
}

// Sort ordena como la vista por defecto: pendientes antes que completadas,
// por vencimiento (sin fecha al final), prioridad y título.
func Sort(ts []Task) {
	sort.SliceStable(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if a.Completed != b.Completed {
			return !a.Completed
		}
		ad, bd := a.Due.Date+" "+a.Due.Time, b.Due.Date+" "+b.Due.Time
		if (a.Due.Date == "") != (b.Due.Date == "") {
			return a.Due.Date != ""
		}
		if ad != bd {
			return ad < bd
		}
		pa, pb := rank(a.Priority), rank(b.Priority)
		if pa != pb {
			return pa < pb
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	})
}

func rank(p int) int {
	switch PriorityClass(p) {
	case PriorityHigh:
		return 0
	case PriorityMedium:
		return 1
	case PriorityLow:
		return 2
	default:
		return 3
	}
}

// refresh vuelve a leer un objeto tras un conflicto y actualiza la caché.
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

func (s *Service) put(ctx context.Context, href string, it *item, cal *ical.Calendar) (Task, error) {
	o, err := s.store.Put(ctx, href, cal, it.obj.ETag)
	switch {
	case errors.Is(err, dav.ErrConflict):
		return Task{}, s.refresh(ctx, href, it)
	case errors.Is(err, dav.ErrNotFound):
		delete(s.items, href)
		return Task{}, ErrGone
	case err != nil:
		return Task{}, err
	}
	it.obj = *o
	return FromCalendar(href, it.list, o.Cal, s.loc())
}

// Save crea la tarea (Href vacío) o guarda los cambios. Si cambia de lista, la
// crea en la nueva y la borra de la anterior, con el mismo UID.
func (s *Service) Save(ctx context.Context, t Task) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc, now := s.loc(), s.now()
	if t.Href == "" {
		if t.List == "" {
			return Task{}, errors.New("elija una lista")
		}
		cal, err := NewCalendar(t, loc, now)
		if err != nil {
			return Task{}, err
		}
		href := dav.ObjectPath(t.List, Master(cal).Props.Get(ical.PropUID).Value)
		o, err := s.store.Put(ctx, href, cal, "")
		if err != nil {
			return Task{}, err
		}
		s.items[o.Path] = &item{list: t.List, obj: *o}
		return FromCalendar(o.Path, t.List, o.Cal, loc)
	}

	it, ok := s.items[t.Href]
	if !ok {
		return Task{}, ErrGone
	}
	cal, err := Clone(it.obj.Cal, now)
	if err != nil {
		return Task{}, err
	}
	if err := ApplyEdits(cal, t, loc, now); err != nil {
		return Task{}, err
	}
	if t.List == "" || t.List == it.list {
		return s.put(ctx, t.Href, it, cal)
	}

	// Cambio de lista.
	uid := Master(cal).Props.Get(ical.PropUID).Value
	newHref := dav.ObjectPath(t.List, uid)
	o, err := s.store.Put(ctx, newHref, cal, "")
	if err != nil {
		return Task{}, err
	}
	if err := s.store.Delete(ctx, t.Href, it.obj.ETag); err != nil {
		s.items[o.Path] = &item{list: t.List, obj: *o}
		return Task{}, errors.New("la tarea se ha copiado a la nueva lista, pero no se ha podido borrar de la anterior: sincronice y bórrela a mano")
	}
	delete(s.items, t.Href)
	s.items[o.Path] = &item{list: t.List, obj: *o}
	return FromCalendar(o.Path, t.List, o.Cal, loc)
}

// Toggle completa o reabre una tarea; las repetitivas se adelantan.
func (s *Service) Toggle(ctx context.Context, href string) (ToggleResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[href]
	if !ok {
		return ToggleResult{}, ErrGone
	}
	loc, now := s.loc(), s.now()
	cal, err := Clone(it.obj.Cal, now)
	if err != nil {
		return ToggleResult{}, err
	}
	res, err := ApplyToggle(cal, loc, now)
	if err != nil {
		return ToggleResult{}, err
	}
	// Ante un conflicto no se reintenta: si la tarea se completó en otro
	// dispositivo, repetir adelantaría la fecha dos veces.
	if _, err := s.put(ctx, href, it, cal); err != nil {
		return ToggleResult{}, err
	}
	return res, nil
}

// Delete borra la tarea y sus subtareas (como DavTasks). Devuelve cuántas.
func (s *Service) Delete(ctx context.Context, href string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[href]
	if !ok {
		return 0, ErrGone
	}
	loc := s.loc()
	order := s.descendants(href, it, loc, map[string]bool{})
	deleted := 0
	for i := len(order) - 1; i >= 0; i-- {
		h := order[i]
		cur := s.items[h]
		err := s.store.Delete(ctx, h, cur.obj.ETag)
		if errors.Is(err, dav.ErrConflict) {
			_ = s.refresh(ctx, h, cur)
			return deleted, errors.New("una de las tareas había cambiado en el servidor; se ha recargado y no se ha borrado")
		}
		if err != nil {
			return deleted, err
		}
		delete(s.items, h)
		deleted++
	}
	return deleted, nil
}

// descendants devuelve la tarea y sus subtareas, de la raíz a las hojas.
func (s *Service) descendants(href string, it *item, loc *time.Location, seen map[string]bool) []string {
	if seen[href] {
		return nil
	}
	seen[href] = true
	out := []string{href}
	t, err := FromCalendar(href, it.list, it.obj.Cal, loc)
	if err != nil || t.UID == "" {
		return out
	}
	for h, other := range s.items {
		if other.list != it.list || seen[h] {
			continue
		}
		child, err := FromCalendar(h, other.list, other.obj.Cal, loc)
		if err == nil && child.Parent == t.UID {
			out = append(out, s.descendants(h, other, loc, seen)...)
		}
	}
	return out
}
