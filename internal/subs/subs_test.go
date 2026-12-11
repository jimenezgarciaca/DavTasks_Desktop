package subs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type memSecrets map[string]string

func (m memSecrets) Set(id, u string) error { m[id] = u; return nil }
func (m memSecrets) Get(id string) (string, error) {
	u, ok := m[id]
	if !ok {
		return "", errors.New("no")
	}
	return u, nil
}
func (m memSecrets) Delete(id string) error { delete(m, id); return nil }

const festivos = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//prueba//ES\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Europe/Madrid\r\nBEGIN:STANDARD\r\nDTSTART:19701025T030000\r\nTZOFFSETFROM:+0200\r\nTZOFFSETTO:+0100\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:navidad\r\nDTSTAMP:20260101T000000Z\r\nDTSTART;VALUE=DATE:20261225\r\nSUMMARY:Navidad\r\nRRULE:FREQ=YEARLY\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:reyes\r\nDTSTAMP:20260101T000000Z\r\nDTSTART;VALUE=DATE:20270106\r\nSUMMARY:Reyes\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:navidad\r\nDTSTAMP:20260101T000000Z\r\nRECURRENCE-ID;VALUE=DATE:20271225\r\nDTSTART;VALUE=DATE:20271225\r\nSUMMARY:Navidad (sábado)\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestSplitGroupsByUID(t *testing.T) {
	cals, err := Split([]byte(festivos))
	if err != nil {
		t.Fatal(err)
	}
	if len(cals) != 2 {
		t.Fatalf("se esperaban 2 recursos, hay %d", len(cals))
	}
	if len(cals[0].Children) != 3 || cals[0].Children[0].Name != "VTIMEZONE" {
		t.Fatalf("navidad debe llevar la zona y sus dos VEVENT: %d", len(cals[0].Children))
	}
	if _, err := Split([]byte("<html>no</html>")); err == nil {
		t.Fatal("HTML debe fallar")
	}
}

func TestNormalize(t *testing.T) {
	ctx := context.Background()
	public := func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("203.0.113.5")}, nil
	}
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"webcal://example.com/f.ics", "https://example.com/f.ics", true},
		{"https://example.com/a.ics?token=x#frag", "https://example.com/a.ics?token=x", true},
		{"http://example.com/a.ics", "", false},
		{"http://192.0.2.1/a.ics", "", false},
		{"http://10.1.2.3:8080/a.ics", "http://10.1.2.3:8080/a.ics", true},
		{"ftp://example.com/a.ics", "", false},
		{"https://", "", false},
		{"https://example.com/" + strings.Repeat("a", 2100), "", false},
	}
	for _, c := range cases {
		got, err := Normalize(ctx, c.in, public)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("%q: got %q, %v", c.in, got, err)
		}
	}
}

func newManager(t *testing.T, client *http.Client) (*Manager, memSecrets) {
	t.Helper()
	sec := memSecrets{}
	m, err := New(t.TempDir(), sec, client)
	if err != nil {
		t.Fatal(err)
	}
	return m, sec
}

func TestAddCacheRemove(t *testing.T) {
	var hits atomic.Int32
	fail := atomic.Bool{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "no", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte(festivos))
	}))
	defer srv.Close()
	m, sec := newManager(t, srv.Client())
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	ctx := context.Background()

	s, err := m.Add(ctx, "Festivos", srv.URL+"/f.ics?token=secreto", "#6750a4")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.ID, Prefix) || sec[s.ID] == "" {
		t.Fatalf("%+v %v", s, sec)
	}
	b, _ := os.ReadFile(m.path())
	if strings.Contains(string(b), "secreto") || strings.Contains(string(b), "127.0.0.1") {
		t.Fatalf("la URL no debe ir al fichero: %s", b)
	}
	// Se vuelve a leer la lista desde disco.
	m2, err := New(m.dir, sec, srv.Client())
	if err != nil || len(m2.List()) != 1 || m2.List()[0].Name != "Festivos" {
		t.Fatalf("%v %+v", err, m2.List())
	}

	if cals, err := m.Calendars(ctx, s.ID); err != nil || len(cals) != 2 || hits.Load() != 1 {
		t.Fatalf("copia en memoria: %v %d %d", err, len(cals), hits.Load())
	}
	// Caducada y con el servidor fallando: se devuelve la copia y el error.
	now = now.Add(TTL + time.Minute)
	fail.Store(true)
	cals, err := m.Calendars(ctx, s.ID)
	if err == nil || len(cals) != 2 || hits.Load() != 2 {
		t.Fatalf("copia anterior: %v %d %d", err, len(cals), hits.Load())
	}
	if strings.Contains(err.Error(), "secreto") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("el error no debe mostrar la URL: %v", err)
	}

	if err := m.Remove(s.ID); err != nil {
		t.Fatal(err)
	}
	if len(sec) != 0 || len(m.List()) != 0 || m.Has(s.ID) {
		t.Fatal("no se ha borrado")
	}
}

func TestAddRejectsNonCalendar(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>inicio de sesión</html>"))
	}))
	defer srv.Close()
	m, sec := newManager(t, srv.Client())
	if _, err := m.Add(context.Background(), "Mal", srv.URL, ""); err == nil {
		t.Fatal("se esperaba error")
	}
	if len(sec) != 0 || len(m.List()) != 0 {
		t.Fatal("no debe guardar nada")
	}
}

func TestRedirectToHTTPRejected(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(festivos))
	}))
	defer plain.Close()
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL, http.StatusFound)
	}))
	defer tls.Close()
	client := DefaultClient()
	client.Transport = tls.Client().Transport
	m, _ := newManager(t, client)
	if _, err := m.Add(context.Background(), "R", tls.URL, ""); err == nil {
		t.Fatal("la redirección a http debe fallar")
	}
}

func TestSizeLimit(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", MaxBytes+10)))
	}))
	defer srv.Close()
	m, _ := newManager(t, srv.Client())
	_, err := m.Add(context.Background(), "Grande", srv.URL, "")
	if err == nil || !strings.Contains(err.Error(), "grande") {
		t.Fatalf("%v", err)
	}
}
