package dav

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCardsReport(t *testing.T) {
	var gotPut, gotMatch, gotType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "REPORT":
			b, _ := io.ReadAll(r.Body)
			if r.Header.Get("Depth") != "1" || !strings.Contains(string(b), "addressbook-query") {
				t.Errorf("REPORT: %s %s", r.Header.Get("Depth"), b)
			}
			w.WriteHeader(http.StatusMultiStatus)
			io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:card="urn:ietf:params:xml:ns:carddav">`+
				`<d:response><d:href>/ab/</d:href><d:propstat><d:prop><d:getetag>"x"</d:getetag></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`+
				`<d:response><d:href>http://example.com/ab/Mar%C3%ADa.vcf</d:href><d:propstat><d:prop><d:getetag>"e1"</d:getetag>`+
				`<card:address-data>BEGIN:VCARD&#13;
VERSION:3.0&#13;
FN:María&#13;
END:VCARD&#13;
</card:address-data></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`+
				`<d:response><d:href>/ab/roto.vcf</d:href><d:propstat><d:prop><card:address-data/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat></d:response>`+
				`</d:multistatus>`)
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			gotPut, gotMatch, gotType = string(b), r.Header.Get("If-Match"), r.Header.Get("Content-Type")
			w.Header().Set("ETag", `"e2"`)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	c, _ := New(srv.URL+"/", "u", "p")
	cards, skipped, err := c.Cards(context.Background(), "/ab/")
	if err != nil || len(cards) != 1 || skipped != 1 {
		t.Fatalf("%v %d %d", err, len(cards), skipped)
	}
	if cards[0].Path != "/ab/María.vcf" || cards[0].ETag != "e1" || !strings.Contains(cards[0].Data, "FN:María\r\n") {
		t.Fatalf("%+v", cards[0])
	}
	o, err := c.PutCard(context.Background(), cards[0].Path, cards[0].Data, "e1")
	if err != nil || o.ETag != "e2" || gotMatch != `"e1"` || gotPut != cards[0].Data || !strings.HasPrefix(gotType, "text/vcard") {
		t.Fatalf("put: %v %+v %q %q", err, o, gotMatch, gotType)
	}
	if CardPath("/ab", "u1") != "/ab/u1.vcf" {
		t.Fatal(CardPath("/ab", "u1"))
	}
}
