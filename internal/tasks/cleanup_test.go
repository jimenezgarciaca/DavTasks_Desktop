package tasks

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
)

// vtodo arma un recurso de prueba con las líneas dadas dentro del VTODO.
func vtodo(uid string, lines ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//prueba//ES\r\nBEGIN:VTODO\r\nUID:" + uid +
		"\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:" + uid + "\r\n" + strings.Join(lines, "\r\n") +
		"\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
}

func cleanupStore(t *testing.T) *memStore {
	m := newMem()
	add := func(name, body string) {
		m.objs[lista+name+".ics"] = dav.Object{Path: lista + name + ".ics", ETag: "e-" + name, Cal: decode(t, body)}
	}
	const done = "STATUS:COMPLETED"
	// Hoy es 2026-12-11: corte de 1 mes 2026-11-11, de 3 meses 2026-09-11.
	add("antigua", vtodo("antigua", done, "COMPLETED:20261001T100000Z"))
	add("reciente", vtodo("reciente", done, "COMPLETED:20261205T100000Z"))
	add("pendiente", vtodo("pendiente", "STATUS:NEEDS-ACTION", "LAST-MODIFIED:20250101T000000Z"))
	add("activa", vtodo("activa", "RRULE:FREQ=WEEKLY", "DUE;VALUE=DATE:20261215", "LAST-MODIFIED:20250101T000000Z"))
	add("terminada", vtodo("terminada", done, "RRULE:FREQ=WEEKLY;COUNT=3", "COMPLETED:20260801T100000Z"))
	add("abierta", vtodo("abierta", done, "RRULE:FREQ=WEEKLY", "COMPLETED:20260801T100000Z"))
	add("sinfecha", vtodo("sinfecha", done))
	add("modificada", vtodo("modificada", done, "LAST-MODIFIED:20260920T100000Z"))
	add("padre", vtodo("padre", done, "COMPLETED:20260801T100000Z"))
	add("hijapend", vtodo("hijapend", "RELATED-TO;RELTYPE=PARENT:padre"))
	add("padre2", vtodo("padre2", done, "COMPLETED:20260801T100000Z"))
	add("hija2", vtodo("hija2", done, "COMPLETED:20260802T100000Z", "RELATED-TO;RELTYPE=PARENT:padre2"))
	// Principal pendiente con una ocurrencia completada hace tiempo.
	m.objs[lista+"ocurr.ics"] = dav.Object{Path: lista + "ocurr.ics", ETag: "e-ocurr", Cal: decode(t,
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//prueba//ES\r\n"+
			"BEGIN:VTODO\r\nUID:ocurr\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:x\r\nRRULE:FREQ=DAILY\r\nDUE;VALUE=DATE:20261215\r\nEND:VTODO\r\n"+
			"BEGIN:VTODO\r\nUID:ocurr\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:x\r\nRECURRENCE-ID;VALUE=DATE:20260101\r\nSTATUS:COMPLETED\r\nCOMPLETED:20260101T100000Z\r\nEND:VTODO\r\n"+
			"END:VCALENDAR\r\n")}
	// Solo una ocurrencia suelta, sin principal.
	m.objs[lista+"suelta.ics"] = dav.Object{Path: lista + "suelta.ics", ETag: "e-suelta", Cal: decode(t,
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//prueba//ES\r\n"+
			"BEGIN:VTODO\r\nUID:suelta\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:x\r\nRECURRENCE-ID;VALUE=DATE:20260101\r\nSTATUS:COMPLETED\r\nCOMPLETED:20260101T100000Z\r\nEND:VTODO\r\n"+
			"END:VCALENDAR\r\n")}
	return m
}

func names(hrefs []string) []string {
	out := []string{}
	for _, h := range hrefs {
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(h, lista), ".ics"))
	}
	return out
}

func TestPlanCleanup(t *testing.T) {
	s := newService(cleanupStore(t))
	ctx := context.Background()
	p1, err := s.PlanCleanup(ctx, lista, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Hojas primero (hija2 antes que padre2) y después por nombre.
	want1 := []string{"hija2", "antigua", "modificada", "padre2", "terminada"}
	if got := names(p1.Hrefs); !reflect.DeepEqual(got, want1) {
		t.Fatalf("1 mes: %v, quiero %v", got, want1)
	}
	if p1.Kept != 2 || p1.Before != "2026-11-11" { // abierta y padre (subtarea pendiente)
		t.Fatalf("1 mes: kept %d, before %s", p1.Kept, p1.Before)
	}
	var items []string
	for _, it := range p1.Items {
		items = append(items, it.Title+" "+it.Done)
	}
	wantItems := []string{"padre2 2026-08-01", "terminada 2026-08-01", "hija2 2026-08-02", "modificada 2026-09-20", "antigua 2026-10-01"}
	if !reflect.DeepEqual(items, wantItems) {
		t.Fatalf("revisión: %v", items)
	}
	if len(p1.KeptItems) != 2 || p1.KeptItems[0].Reason == "" || p1.KeptItems[0].Reason == p1.KeptItems[1].Reason {
		t.Fatalf("conservadas: %+v", p1.KeptItems)
	}
	p3, _ := s.PlanCleanup(ctx, lista, 3)
	want3 := []string{"hija2", "padre2", "terminada"}
	if got := names(p3.Hrefs); !reflect.DeepEqual(got, want3) {
		t.Fatalf("3 meses: %v, quiero %v", got, want3)
	}
	if _, err := s.PlanCleanup(ctx, lista, 2); err == nil {
		t.Fatal("solo 1 o 3 meses")
	}
}

func TestCleanupDeletesOnlyConfirmedAndUnchanged(t *testing.T) {
	m := cleanupStore(t)
	s := newService(m)
	ctx := context.Background()
	p, _ := s.PlanCleanup(ctx, lista, 1)
	// Otro dispositivo cambia «modificada» tras la confirmación.
	o := m.objs[lista+"modificada.ics"]
	o.ETag = "otro"
	m.objs[lista+"modificada.ics"] = o
	confirmed := append([]string{lista + "pendiente.ics"}, p.Hrefs...)
	res, err := s.Cleanup(ctx, lista, 1, confirmed)
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 4 || res.Failed != 1 {
		t.Fatalf("resultado %+v", res)
	}
	for _, n := range []string{"pendiente", "activa", "reciente", "abierta", "sinfecha", "padre", "hijapend", "ocurr", "suelta", "modificada"} {
		if _, ok := m.objs[lista+n+".ics"]; !ok {
			t.Errorf("%s no debía borrarse", n)
		}
	}
	for _, n := range []string{"antigua", "terminada", "padre2", "hija2"} {
		if _, ok := m.objs[lista+n+".ics"]; ok {
			t.Errorf("%s debía borrarse", n)
		}
	}
}
