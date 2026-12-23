package tasks

import (
	"sort"
	"strings"
	"unicode"
)

// TagCount es una etiqueta (CATEGORIES) con el número de tareas pendientes
// que la usan.
type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

var foldMap = map[rune]rune{
	'á': 'a', 'à': 'a', 'ä': 'a', 'â': 'a', 'ã': 'a',
	'é': 'e', 'è': 'e', 'ë': 'e', 'ê': 'e',
	'í': 'i', 'ì': 'i', 'ï': 'i', 'î': 'i',
	'ó': 'o', 'ò': 'o', 'ö': 'o', 'ô': 'o', 'õ': 'o',
	'ú': 'u', 'ù': 'u', 'ü': 'u', 'û': 'u',
	'ñ': 'n', 'ç': 'c',
}

// FoldTag pasa a minúsculas y quita tildes, para comparar etiquetas. Debe
// coincidir con sinTildes de frontend/dist/filters.js.
func FoldTag(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		r = unicode.ToLower(r)
		if f, ok := foldMap[r]; ok {
			r = f
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Tags devuelve las etiquetas de las tareas en memoria (todas las listas
// leídas), ordenadas por uso. Si una etiqueta aparece con grafías distintas,
// se queda la más usada.
func (s *Service) Tags() []TagCount {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc := s.loc()
	type acc struct {
		total    int
		spelling map[string]int
	}
	byKey := map[string]*acc{}
	for href, it := range s.items {
		t, err := FromCalendar(href, it.list, it.obj.Cal, loc)
		if err != nil {
			continue
		}
		for _, g := range t.Tags {
			k := FoldTag(g)
			if k == "" {
				continue
			}
			a := byKey[k]
			if a == nil {
				a = &acc{spelling: map[string]int{}}
				byKey[k] = a
			}
			if !t.Completed {
				a.total++
			}
			a.spelling[strings.TrimSpace(g)]++
		}
	}
	out := make([]TagCount, 0, len(byKey))
	for _, a := range byKey {
		best, n := "", -1
		for sp, c := range a.spelling {
			if c > n || (c == n && sp < best) {
				best, n = sp, c
			}
		}
		out = append(out, TagCount{Name: best, Count: a.total})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return FoldTag(out[i].Name) < FoldTag(out[j].Name)
	})
	return out
}

// CanonicalTags sustituye cada etiqueta que solo se diferencia de una
// existente en mayúsculas o tildes por la grafía existente, y quita
// repetidas. Las erratas no se corrigen aquí: la interfaz las sugiere.
func CanonicalTags(tags []string, known []TagCount) []string {
	idx := map[string]string{}
	for _, k := range known {
		idx[FoldTag(k.Name)] = k.Name
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		k := FoldTag(t)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		if e, ok := idx[k]; ok {
			t = e
		}
		out = append(out, t)
	}
	return out
}
