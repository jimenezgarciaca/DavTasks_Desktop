package dav

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUserAddress(t *testing.T) {
	for want, hrefs := range map[string]string{
		"yo@example.com": `<d:href>/dav/principals/usuario/</d:href><d:href>mailto:yo@example.com</d:href>`,
		"":               `<d:href>/dav/principals/usuario/</d:href>`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusMultiStatus)
			io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:cal="urn:ietf:params:xml:ns:caldav"><d:response><d:href>/dav/principals/usuario/</d:href><d:propstat><d:prop><cal:calendar-user-address-set>`+hrefs+`</cal:calendar-user-address-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
		}))
		c, err := New(srv.URL, "usuario", "clave")
		if err != nil {
			t.Fatal(err)
		}
		c.principal = "/dav/principals/usuario/"
		got, err := c.UserAddress(context.Background())
		srv.Close()
		if err != nil || got != want {
			t.Errorf("%q, %v; se esperaba %q", got, err, want)
		}
	}
}
