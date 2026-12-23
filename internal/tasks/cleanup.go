package tasks

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
)

// CleanupPlan son las completadas de una lista que se pueden borrar.
type CleanupPlan struct {
	Months    int           `json:"months"`
	Before    string        `json:"before"` // AAAA-MM-DD: completadas antes de esta fecha
	Hrefs     []string      `json:"hrefs"`  // en orden de borrado
	Kept      int           `json:"kept"`   // completadas antiguas que no se borran
	Items     []CleanupItem `json:"items"`  // las que se borran, de la más antigua a la más reciente
	KeptItems []CleanupItem `json:"keptItems"`
}

// CleanupItem es una tarea del plan tal como se enseña al revisar.
type CleanupItem struct {
	Href   string `json:"href"`
	Title  string `json:"title"`
	Done   string `json:"done"`   // AAAA-MM-DD, fecha de finalización usada
	Reason string `json:"reason"` // solo en las conservadas
}

// CleanupResult resume un borrado de completadas.
type CleanupResult struct {
	Deleted int `json:"deleted"`
	Failed  int `json:"failed"`
}

type cleanInfo struct {
	uid, parent string
	title       string
	when        time.Time
	old         bool // completada antes del corte
	ok          bool // se puede borrar por sí misma
}

// cutoff devuelve el límite de antigüedad; solo se admiten 1 y 3 meses.
func (s *Service) cutoff(months int) (time.Time, error) {
	if months != 1 && months != 3 {
		return time.Time{}, errors.New("periodo no válido")
	}
	return s.now().In(s.loc()).AddDate(0, -months, 0), nil
}

// completedAt da la fecha de finalización: COMPLETED o, si falta, LAST-MODIFIED.
func completedAt(comp *ical.Component) (time.Time, bool) {
	for _, name := range []string{ical.PropCompleted, ical.PropLastModified} {
		if p := comp.Props.Get(name); p != nil {
			if v, err := p.DateTime(time.UTC); err == nil && !v.IsZero() {
				return v, true
			}
		}
	}
	return time.Time{}, false
}

// finished indica que una repetitiva ya no tiene más repeticiones (COUNT o UNTIL).
// Una repetitiva abierta completada la ha marcado otro cliente: no se borra.
func finished(comp *ical.Component) bool {
	p := comp.Props.Get(ical.PropRecurrenceRule)
	if p == nil {
		return true
	}
	r := strings.ToUpper(p.Value)
	return strings.Contains(r, "COUNT=") || strings.Contains(r, "UNTIL=")
}

func (s *Service) planLocked(list string, months int) (CleanupPlan, error) {
	cut, err := s.cutoff(months)
	if err != nil {
		return CleanupPlan{}, err
	}
	loc := s.loc()
	infos := map[string]*cleanInfo{}
	children := map[string][]string{}
	for h, it := range s.items {
		if it.list != list {
			continue
		}
		comp := Master(it.obj.Cal)
		if comp == nil || comp.Props.Get(ical.PropRecurrenceID) != nil {
			continue // solo ocurrencias sueltas: se juzgan por la principal, que no está
		}
		t, err := FromCalendar(h, list, it.obj.Cal, loc)
		if err != nil {
			continue
		}
		in := &cleanInfo{uid: t.UID, parent: t.Parent, title: t.Title}
		if t.Completed {
			if when, ok := completedAt(comp); ok && when.Before(cut) {
				in.old = true
				in.when = when
				in.ok = finished(comp)
			}
		}
		infos[h] = in
		if t.Parent != "" {
			children[t.Parent] = append(children[t.Parent], h)
		}
	}

	// Una tarea solo se borra si todas sus subtareas se borran también.
	memo := map[string]bool{}
	var can func(h string, seen map[string]bool) bool
	can = func(h string, seen map[string]bool) bool {
		if v, ok := memo[h]; ok {
			return v
		}
		in := infos[h]
		if in == nil || !in.ok || seen[h] {
			return false
		}
		seen[h] = true
		res := true
		if in.uid != "" {
			for _, c := range children[in.uid] {
				if !can(c, seen) {
					res = false
					break
				}
			}
		}
		delete(seen, h)
		memo[h] = res
		return res
	}

	plan := CleanupPlan{Months: months, Before: cut.Format("2006-01-02"), Hrefs: []string{},
		Items: []CleanupItem{}, KeptItems: []CleanupItem{}}
	when := map[string]time.Time{}
	for h, in := range infos {
		item := CleanupItem{Href: h, Title: in.title, Done: in.when.In(loc).Format("2006-01-02")}
		when[h] = in.when
		switch {
		case can(h, map[string]bool{}):
			plan.Hrefs = append(plan.Hrefs, h)
			plan.Items = append(plan.Items, item)
		case in.old:
			plan.Kept++
			item.Reason = "tiene subtareas que no se borran"
			if !in.ok {
				item.Reason = "repetición sin final"
			}
			plan.KeptItems = append(plan.KeptItems, item)
		}
	}
	for _, list := range [][]CleanupItem{plan.Items, plan.KeptItems} {
		sort.Slice(list, func(i, j int) bool {
			a, b := when[list[i].Href], when[list[j].Href]
			if !a.Equal(b) {
				return a.Before(b)
			}
			return list[i].Href < list[j].Href
		})
	}
	// Primero las hojas: así nunca queda una subtarea sin su tarea padre.
	depth := func(h string) int {
		d := 0
		for cur, seen := infos[h], map[string]bool{}; cur != nil && cur.parent != "" && d < 64; d++ {
			var next *cleanInfo
			for oh, o := range infos {
				if o.uid == cur.parent && !seen[oh] {
					seen[oh] = true
					next = o
					break
				}
			}
			if next == nil {
				break
			}
			cur = next
		}
		return d
	}
	depths := map[string]int{}
	for _, h := range plan.Hrefs {
		depths[h] = depth(h)
	}
	sort.Slice(plan.Hrefs, func(i, j int) bool {
		a, b := plan.Hrefs[i], plan.Hrefs[j]
		if depths[a] != depths[b] {
			return depths[a] > depths[b]
		}
		return a < b
	})
	return plan, nil
}

// PlanCleanup vuelve a leer la lista y calcula qué completadas se borrarían.
func (s *Service) PlanCleanup(ctx context.Context, list string, months int) (CleanupPlan, error) {
	if _, _, err := s.Load(ctx, list); err != nil {
		return CleanupPlan{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.planLocked(list, months)
}

// Cleanup borra las completadas confirmadas. Solo borra las que siguen en el
// plan con los datos actuales; cada una con If-Match.
func (s *Service) Cleanup(ctx context.Context, list string, months int, confirmed []string) (CleanupResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	plan, err := s.planLocked(list, months)
	if err != nil {
		return CleanupResult{}, err
	}
	want := map[string]bool{}
	for _, h := range confirmed {
		want[h] = true
	}
	var res CleanupResult
	for _, h := range plan.Hrefs {
		if !want[h] {
			continue
		}
		it := s.items[h]
		err := s.store.Delete(ctx, h, it.obj.ETag)
		switch {
		case err == nil, errors.Is(err, dav.ErrNotFound):
			delete(s.items, h)
			res.Deleted++
		case errors.Is(err, dav.ErrConflict):
			_ = s.refresh(ctx, h, it)
			res.Failed++
		default:
			res.Failed++
		}
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
	}
	return res, nil
}
