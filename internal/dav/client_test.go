package dav

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
)

const sample = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//prueba//ES\r\nBEGIN:VTODO\r\nUID:t1@example.com\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:Tarea\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"

func parse(t *testing.T, s string) *ical.Calendar {
	t.Helper()
	cal, err := ical.NewDecoder(strings.NewReader(s)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

// fakeServer guarda un único objeto y aplica If-Match / If-None-Match.
type fakeServer struct {
	mu        sync.Mutex
	etag      string
	body      string
	omitETag  bool
	lastAuth  string
	lastMatch string
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	user, pass, _ := r.BasicAuth()
	f.lastAuth = user + ":" + pass
	switch r.Method {
	case http.MethodPut:
		f.lastMatch = r.Header.Get("If-Match")
		if r.Header.Get("If-None-Match") == "*" && f.etag != "" {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		if m := r.Header.Get("If-Match"); m != "" && m != `"`+f.etag+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		b, _ := io.ReadAll(r.Body)
		f.body = string(b)
		f.etag = f.etag + "x"
		if !f.omitETag {
			w.Header().Set("ETag", `"`+f.etag+`"`)
		}
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		if f.etag == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", `"`+f.etag+`"`)
		io.WriteString(w, f.body)
	case http.MethodDelete:
		if m := r.Header.Get("If-Match"); m != "" && m != `"`+f.etag+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		f.etag, f.body = "", ""
		w.WriteHeader(http.StatusNoContent)
	}
}

func TestPutCreateUpdateConflictDelete(t *testing.T) {
	f := &fakeServer{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c, err := New(srv.URL+"/dav/", "usuario", "secreto")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p := "/dav/calendars/usuario/lista/t1.ics"

	obj, err := c.Put(ctx, p, parse(t, sample), "")
	if err != nil {
		t.Fatal("crear:", err)
	}
	if f.lastAuth != "usuario:secreto" {
		t.Fatal("no se envió la autenticación")
	}
	if _, err := c.Put(ctx, p, parse(t, sample), ""); !errors.Is(err, ErrConflict) {
		t.Fatal("crear sobre un objeto existente debe dar conflicto:", err)
	}
	obj2, err := c.Put(ctx, p, parse(t, sample), obj.ETag)
	if err != nil {
		t.Fatal("actualizar:", err)
	}
	if f.lastMatch != `"`+obj.ETag+`"` {
		t.Fatalf("If-Match = %q", f.lastMatch)
	}
	if _, err := c.Put(ctx, p, parse(t, sample), obj.ETag); !errors.Is(err, ErrConflict) {
		t.Fatal("ETag antiguo debe dar conflicto:", err)
	}
	if err := c.Delete(ctx, p, obj.ETag); !errors.Is(err, ErrConflict) {
		t.Fatal("borrar con ETag antiguo debe dar conflicto:", err)
	}
	if err := c.Delete(ctx, p, obj2.ETag); err != nil {
		t.Fatal("borrar:", err)
	}
	if err := c.Delete(ctx, p, ""); err != nil {
		t.Fatal("borrar lo que ya no existe no es un error:", err)
	}
}

func TestPutWithoutETagRereads(t *testing.T) {
	f := &fakeServer{omitETag: true}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c, _ := New(srv.URL+"/", "u", "p")
	obj, err := c.Put(context.Background(), "/a.ics", parse(t, sample), "")
	if err != nil {
		t.Fatal(err)
	}
	if obj.ETag == "" {
		t.Fatal("sin ETag en la respuesta del PUT hay que volver a leer el objeto")
	}
}

func TestAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c, _ := New(srv.URL+"/", "u", "p")
	if _, err := c.Get(context.Background(), "/a.ics"); !errors.Is(err, ErrAuth) {
		t.Fatal("401 debe ser ErrAuth:", err)
	}
}

func TestParseServerURL(t *testing.T) {
	for _, bad := range []string{"", "example.com/dav", "ftp://example.com/", "https://user:pw@example.com/"} {
		if _, err := ParseServerURL(bad); err == nil {
			t.Errorf("%q debería rechazarse", bad)
		}
	}
	u, err := ParseServerURL(" https://example.com ")
	if err != nil || u.Path != "/" {
		t.Fatalf("ParseServerURL = %v, %v", u, err)
	}
}

func TestClassify(t *testing.T) {
	cols := Classify([]caldav.Calendar{
		{Path: "/dav/calendars/u/tareas/", Name: "Tareas", SupportedComponentSet: []string{"VTODO"}},
		{Path: "/dav/calendars/u/cal/", SupportedComponentSet: []string{"VEVENT"}},
		{Path: "/dav/calendars/u/mixto/", Name: "Mixto"},
		{Path: "/dav/calendars/u/notas/", Name: "Notas", SupportedComponentSet: []string{"VJOURNAL"}},
	})
	if len(cols) != 3 {
		t.Fatalf("%d colecciones, quiero 3 (sin la de notas)", len(cols))
	}
	if !cols[0].Tasks || cols[0].Events || cols[1].Tasks || !cols[1].Events || !cols[2].Tasks || !cols[2].Events {
		t.Fatalf("clasificación incorrecta: %+v", cols)
	}
	if cols[1].Name != "cal" {
		t.Fatalf("sin nombre debe usarse el último tramo de la ruta, no %q", cols[1].Name)
	}
}

func TestETag(t *testing.T) {
	if NormalizeETag(`W/"abc"`) != "abc" || QuoteETag("abc") != `"abc"` || QuoteETag(`"abc"`) != `"abc"` {
		t.Fatal("normalización de ETag incorrecta")
	}
}
