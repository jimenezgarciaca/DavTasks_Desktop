package contacts

import (
	"context"
	"strings"
	"testing"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
)

type memStore struct {
	cards map[string]dav.Card
	n     int
}

func (m *memStore) Cards(_ context.Context, book string) ([]dav.Card, int, error) {
	var out []dav.Card
	for p, c := range m.cards {
		if strings.HasPrefix(p, book) {
			out = append(out, c)
		}
	}
	return out, 0, nil
}

func (m *memStore) GetCard(_ context.Context, p string) (*dav.Card, error) {
	c, ok := m.cards[p]
	if !ok {
		return nil, dav.ErrNotFound
	}
	return &c, nil
}

func (m *memStore) PutCard(_ context.Context, p, data, etag string) (*dav.Card, error) {
	old, ok := m.cards[p]
	if (etag == "" && ok) || (etag != "" && (!ok || old.ETag != etag)) {
		return nil, dav.ErrConflict
	}
	m.n++
	c := dav.Card{Path: p, ETag: "e" + strings.Repeat("x", m.n), Data: data}
	m.cards[p] = c
	return &c, nil
}

func (m *memStore) Delete(_ context.Context, p, etag string) error {
	old, ok := m.cards[p]
	if !ok {
		return dav.ErrNotFound
	}
	if old.ETag != etag {
		return dav.ErrConflict
	}
	delete(m.cards, p)
	return nil
}

func TestServiceSaveConflictDelete(t *testing.T) {
	m := &memStore{cards: map[string]dav.Card{"/ab/1.vcf": {Path: "/ab/1.vcf", ETag: "a", Data: davx5}, "/ab/2.vcf": {Path: "/ab/2.vcf", ETag: "b", Data: "basura"}}}
	s := NewService(m)
	ctx := context.Background()
	cs, skipped, err := s.Load(ctx, "/ab/", false)
	if err != nil || len(cs) != 1 || skipped != 1 {
		t.Fatalf("%v %d %d", err, len(cs), skipped)
	}
	ed := cs[0]
	ed.Title = "Arquitecta"
	got, err := s.Save(ctx, ed)
	if err != nil || got.Title != "Arquitecta" || !strings.Contains(m.cards["/ab/1.vcf"].Data, "TITLE:Arquitecta") {
		t.Fatalf("guardar: %v %+v", err, got)
	}
	// Cambio desde otro dispositivo.
	o := m.cards["/ab/1.vcf"]
	o.ETag = "otro"
	m.cards["/ab/1.vcf"] = o
	ed.Title = "Otra cosa"
	if _, err := s.Save(ctx, ed); err != ErrChanged {
		t.Fatalf("conflicto: %v", err)
	}
	if err := s.Delete(ctx, "/ab/1.vcf"); err != nil {
		t.Fatalf("borrar tras recargar: %v", err)
	}
	nuevo, err := s.Save(ctx, Contact{Book: "/ab/", Given: "Nuevo"})
	if err != nil || !strings.HasSuffix(nuevo.Href, ".vcf") || nuevo.Name != "Nuevo" {
		t.Fatalf("alta: %v %+v", err, nuevo)
	}
	s2 := NewService(m)
	cs, _, _ = s2.Load(ctx, "/ab/", true)
	if _, err := s2.Save(ctx, cs[0]); err != ErrReadOnly {
		t.Fatalf("libreta de solo lectura: %v", err)
	}
}
