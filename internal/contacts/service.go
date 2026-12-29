package contacts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
)

// Store es lo que el servicio necesita del servidor.
type Store interface {
	Cards(ctx context.Context, book string) ([]dav.Card, int, error)
	GetCard(ctx context.Context, path string) (*dav.Card, error)
	PutCard(ctx context.Context, path, data, etag string) (*dav.Card, error)
	Delete(ctx context.Context, path, etag string) error
}

// ErrChanged: el contacto cambió en el servidor entre la lectura y el guardado.
var ErrChanged = errors.New("el contacto había cambiado en el servidor (quizá desde el móvil); se ha recargado: revíselo y repita el cambio")

// ErrGone: el contacto ya no existe en el servidor.
var ErrGone = errors.New("el contacto ya no existe en el servidor")

// ErrReadOnly: el contacto no se puede editar desde la app.
var ErrReadOnly = errors.New("este contacto no se puede editar desde la app (formato vCard antiguo)")

type item struct {
	book string
	obj  dav.Card
	card *card
	read Contact
}

// Service guarda en memoria los contactos leídos y escribe con If-Match.
type Service struct {
	mu    sync.Mutex
	store Store
	now   func() time.Time
	items map[string]*item
}

// NewService crea el servicio.
func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now, items: map[string]*item{}}
}

func (s *Service) remember(book string, o dav.Card) (Contact, error) {
	c, err := parseCard(o.Data)
	if err != nil {
		return Contact{}, err
	}
	ct := read(o.Path, book, c)
	s.items[o.Path] = &item{book: book, obj: o, card: c, read: ct}
	return ct, nil
}

// Load devuelve los contactos de una libreta ordenados por nombre.
func (s *Service) Load(ctx context.Context, book string, readOnly bool) ([]Contact, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	objs, skipped, err := s.store.Cards(ctx, book)
	if err != nil {
		return nil, 0, err
	}
	for h, it := range s.items {
		if it.book == book {
			delete(s.items, h)
		}
	}
	out := make([]Contact, 0, len(objs))
	for _, o := range objs {
		ct, err := s.remember(book, o)
		if err != nil {
			skipped++
			continue
		}
		if readOnly {
			ct.ReadOnly = true
			s.items[o.Path].read.ReadOnly = true
		}
		out = append(out, ct)
	}
	Sort(out)
	return out, skipped, nil
}

// Sort ordena por nombre sin distinguir mayúsculas ni tildes.
func Sort(cs []Contact) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := SortKey(cs[i].Name), SortKey(cs[j].Name)
		if a != b {
			return a < b
		}
		return cs[i].Href < cs[j].Href
	})
}

var folder = strings.NewReplacer("á", "a", "à", "a", "ä", "a", "â", "a", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n~", "ç", "c")

// SortKey pliega mayúsculas y tildes; la ñ va detrás de la n.
func SortKey(s string) string {
	return folder.Replace(strings.ToLower(strings.TrimSpace(s)))
}

func newUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Save crea el contacto (Href vacío, con Book) o guarda los cambios.
func (s *Service) Save(ctx context.Context, ed Contact) (Contact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if ed.Href == "" {
		if ed.Book == "" {
			return Contact{}, errors.New("falta la libreta")
		}
		uid := newUID()
		c := newCard(uid)
		empty := read("", ed.Book, c)
		if err := apply(c, empty, ed, now); err != nil {
			return Contact{}, err
		}
		href := dav.CardPath(ed.Book, uid)
		o, err := s.store.PutCard(ctx, href, c.encode(), "")
		if err != nil {
			return Contact{}, err
		}
		return s.remember(ed.Book, *o)
	}
	it, ok := s.items[ed.Href]
	if !ok {
		return Contact{}, ErrGone
	}
	if it.read.ReadOnly {
		return Contact{}, ErrReadOnly
	}
	// Se edita una copia: si el guardado falla, la caché sigue como el servidor.
	c, err := parseCard(it.obj.Data)
	if err != nil {
		return Contact{}, err
	}
	if err := apply(c, it.read, ed, now); err != nil {
		return Contact{}, err
	}
	o, err := s.store.PutCard(ctx, ed.Href, c.encode(), it.obj.ETag)
	switch {
	case errors.Is(err, dav.ErrConflict):
		if r, gerr := s.store.GetCard(ctx, ed.Href); gerr == nil {
			_, _ = s.remember(it.book, *r)
		}
		return Contact{}, ErrChanged
	case errors.Is(err, dav.ErrNotFound):
		delete(s.items, ed.Href)
		return Contact{}, ErrGone
	case err != nil:
		return Contact{}, err
	}
	return s.remember(it.book, *o)
}

// Delete borra el contacto si no ha cambiado en el servidor.
func (s *Service) Delete(ctx context.Context, href string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[href]
	if !ok {
		return ErrGone
	}
	err := s.store.Delete(ctx, href, it.obj.ETag)
	switch {
	case err == nil, errors.Is(err, dav.ErrNotFound):
		delete(s.items, href)
		return nil
	case errors.Is(err, dav.ErrConflict):
		if r, gerr := s.store.GetCard(ctx, href); gerr == nil {
			_, _ = s.remember(it.book, *r)
		}
		return ErrChanged
	}
	return err
}

// Get devuelve el contacto en memoria.
func (s *Service) Get(href string) (Contact, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[href]
	if !ok {
		return Contact{}, false
	}
	return it.read, true
}
