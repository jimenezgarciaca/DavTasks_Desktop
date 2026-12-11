package dav

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// davServer imita las respuestas de sabre/dav (Davis) al descubrimiento.
func davServer(t *testing.T, wantUser, wantPass string) *httptest.Server {
	t.Helper()
	ms := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?><d:multistatus xmlns:d="DAV:" xmlns:cal="urn:ietf:params:xml:ns:caldav" xmlns:x1="http://apple.com/ns/ical/">`+body+`</d:multistatus>`)
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/caldav" {
			http.Redirect(w, r, "/dav/", http.StatusMovedPermanently)
			return
		}
		if u, p, ok := r.BasicAuth(); !ok || u != wantUser || p != wantPass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != "PROPFIND" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/dav/":
			ms(w, `<d:response><d:href>/dav/</d:href><d:propstat><d:prop><d:current-user-principal><d:href>/dav/principals/usuario/</d:href></d:current-user-principal></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
		case "/dav/principals/usuario/":
			ms(w, `<d:response><d:href>/dav/principals/usuario/</d:href><d:propstat><d:prop><cal:calendar-home-set><d:href>/dav/calendars/usuario/</d:href></cal:calendar-home-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
		case "/dav/calendars/usuario/":
			ms(w, `<d:response><d:href>/dav/calendars/usuario/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`+
				`<d:response><d:href>/dav/calendars/usuario/tareas/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/><cal:calendar/></d:resourcetype><d:displayname>Tareas</d:displayname><cal:supported-calendar-component-set><cal:comp name="VTODO"/></cal:supported-calendar-component-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`+
				`<d:response><d:href>/dav/calendars/usuario/agenda/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/><cal:calendar/></d:resourcetype><d:displayname>Agenda</d:displayname><x1:calendar-color>#3366CC</x1:calendar-color><cal:supported-calendar-component-set><cal:comp name="VEVENT"/></cal:supported-calendar-component-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestDiscoverFromDavPath(t *testing.T) {
	srv := davServer(t, "usuario", "secreto")
	defer srv.Close()
	c, _ := New(srv.URL+"/dav/", "usuario", "secreto")
	cols, err := c.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 2 || cols[0].Name != "Tareas" || !cols[0].Tasks || cols[0].Events || cols[1].Name != "Agenda" || !cols[1].Events {
		t.Fatalf("colecciones: %+v", cols)
	}
}

func TestDiscoverFromRootUsesWellKnown(t *testing.T) {
	srv := davServer(t, "usuario", "secreto")
	defer srv.Close()
	c, _ := New(srv.URL, "usuario", "secreto")
	cols, err := c.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 2 {
		t.Fatalf("colecciones: %+v", cols)
	}
}

func TestDiscoverWrongPassword(t *testing.T) {
	srv := davServer(t, "usuario", "secreto")
	defer srv.Close()
	c, _ := New(srv.URL+"/dav/", "usuario", "mal")
	if _, err := c.Discover(context.Background()); !errors.Is(err, ErrAuth) {
		t.Fatal("contraseña incorrecta debe dar ErrAuth:", err)
	}
}
