package dav

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-webdav/caldav"
)

// ctagServer es una colección con un objeto que cuenta las peticiones.
type ctagServer struct {
	mu       sync.Mutex
	ctag     string // vacío: el servidor no da getctag
	reports  int
	propfind int
}

func (f *ctagServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	io.Copy(io.Discard, r.Body)
	switch r.Method {
	case "PROPFIND":
		f.propfind++
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		prop, status := "<cs:getctag>"+f.ctag+"</cs:getctag>", "200 OK"
		if f.ctag == "" {
			prop, status = "<cs:getctag/><d:sync-token/>", "404 Not Found"
		}
		fmt.Fprintf(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:cs="http://calendarserver.org/ns/">`+
			`<d:response><d:href>/cal/lista/</d:href><d:propstat><d:prop>%s</d:prop><d:status>HTTP/1.1 %s</d:status></d:propstat></d:response></d:multistatus>`, prop, status)
	case "REPORT":
		f.reports++
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		fmt.Fprintf(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">`+
			`<d:response><d:href>/cal/lista/t1.ics</d:href><d:propstat><d:prop><d:getetag>"e%d"</d:getetag><c:calendar-data>%s</c:calendar-data></d:prop>`+
			`<d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`, f.reports, sample)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func ctagClient(t *testing.T, f *ctagServer) *Client {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/", "usuario", "clave")
	if err != nil {
		t.Fatal(err)
	}
	c.dav, err = caldav.NewClient(c.http, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestQueryUsesCTag(t *testing.T) {
	f := &ctagServer{ctag: "1"}
	c := ctagClient(t, f)
	ctx := context.Background()
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		objs, _, err := c.Query(ctx, "/cal/lista/", "VTODO")
		if err != nil || len(objs) != 1 {
			t.Fatalf("consulta %d: %v %d", i, err, len(objs))
		}
	}
	if f.reports != 1 || f.propfind != 3 {
		t.Fatalf("sin cambios: %d REPORT, %d PROPFIND", f.reports, f.propfind)
	}
	// Un intervalo dentro de una consulta completa no vuelve a descargar.
	if _, _, err := c.QueryRange(ctx, "/cal/lista/", "VTODO", day, day.AddDate(0, 0, 7)); err != nil || f.reports != 1 {
		t.Fatalf("intervalo cubierto: %v, %d REPORT", err, f.reports)
	}
	// Otro componente es otra consulta.
	c.QueryRange(ctx, "/cal/lista/", "VEVENT", day, day.AddDate(0, 0, 7))
	c.QueryRange(ctx, "/cal/lista/", "VEVENT", day.AddDate(0, 0, 1), day.AddDate(0, 0, 6))
	if f.reports != 2 {
		t.Fatalf("eventos: %d REPORT", f.reports)
	}
	c.QueryRange(ctx, "/cal/lista/", "VEVENT", day, day.AddDate(0, 0, 8))
	if f.reports != 3 {
		t.Fatalf("intervalo mayor: %d REPORT", f.reports)
	}
	// Cambio en el servidor: se vuelve a descargar.
	f.ctag = "2"
	objs, _, _ := c.Query(ctx, "/cal/lista/", "VTODO")
	if f.reports != 4 || objs[0].ETag != "e4" {
		t.Fatalf("tras cambio: %d REPORT, etag %s", f.reports, objs[0].ETag)
	}
	// Escribir en la colección olvida lo guardado aunque la etiqueta no cambie.
	c.Delete(ctx, "/cal/lista/t1.ics", "")
	c.Query(ctx, "/cal/lista/", "VTODO")
	if f.reports != 5 {
		t.Fatalf("tras escribir: %d REPORT", f.reports)
	}
}

func TestQueryWithoutCTagAlwaysDownloads(t *testing.T) {
	f := &ctagServer{}
	c := ctagClient(t, f)
	for i := 0; i < 2; i++ {
		if _, _, err := c.Query(context.Background(), "/cal/lista/", "VTODO"); err != nil {
			t.Fatal(err)
		}
	}
	if f.reports != 2 {
		t.Fatalf("sin getctag: %d REPORT", f.reports)
	}
}

func TestCTagFallsBackToSyncToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Depth") != "0" {
			t.Errorf("Depth %q", r.Header.Get("Depth"))
		}
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, `<d:multistatus xmlns:d="DAV:"><d:response><d:href>/x/</d:href>`+
			`<d:propstat><d:prop><d:sync-token>http://example.com/ns/sync/7</d:sync-token></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>`+
			`</d:response></d:multistatus>`)
	}))
	defer srv.Close()
	c, _ := New(srv.URL+"/", "u", "p")
	tag, err := c.CTag(context.Background(), "/x/")
	if err != nil || !strings.HasSuffix(tag, "/7") {
		t.Fatalf("%q %v", tag, err)
	}
}
