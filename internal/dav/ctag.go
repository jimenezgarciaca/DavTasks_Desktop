package dav

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// La lectura periódica solo descarga una colección si ha cambiado. Para
// saberlo pide su getctag (o su sync-token, que sabre/dav cambia igual en cada
// escritura) con un PROPFIND de profundidad 0. Si el servidor no da ninguno,
// se descarga siempre, como antes.

const ctagBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:cs="http://calendarserver.org/ns/"><d:prop><cs:getctag/><d:sync-token/></d:prop></d:propfind>`

// maxEntries es cuántas consultas distintas se recuerdan por colección
// (vista de tareas, intervalo visible del calendario, avisos).
const maxEntries = 4

type cacheEntry struct {
	component  string
	start, end time.Time
	ctag       string
	objs       []Object
	skipped    int
}

type queryCache struct {
	mu      sync.Mutex
	entries map[string][]cacheEntry // por colección
}

func collectionKey(p string) string { return strings.TrimSuffix(p, "/") }

// covers indica si una consulta guardada incluye la pedida. Devolver objetos de
// más no importa: quien los usa los vuelve a filtrar por fechas.
func (e cacheEntry) covers(component string, start, end time.Time) bool {
	if e.component != component {
		return false
	}
	if e.start.IsZero() && e.end.IsZero() {
		return true
	}
	if start.IsZero() || end.IsZero() {
		return false
	}
	return !e.start.After(start) && !e.end.Before(end)
}

func (q *queryCache) lookup(collection, component string, start, end time.Time, ctag string) ([]Object, int, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, e := range q.entries[collectionKey(collection)] {
		if e.ctag == ctag && e.covers(component, start, end) {
			return e.objs, e.skipped, true
		}
	}
	return nil, 0, false
}

func (q *queryCache) store(collection string, e cacheEntry) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.entries == nil {
		q.entries = map[string][]cacheEntry{}
	}
	k := collectionKey(collection)
	keep := []cacheEntry{e}
	for _, old := range q.entries[k] {
		// Las de otra etiqueta ya no sirven; las cubiertas por la nueva sobran.
		if old.ctag != e.ctag || e.covers(old.component, old.start, old.end) {
			continue
		}
		if len(keep) < maxEntries {
			keep = append(keep, old)
		}
	}
	q.entries[k] = keep
}

// forget borra lo guardado de la colección de un objeto escrito o releído.
func (q *queryCache) forget(objectPath string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.entries, collectionKey(path.Dir(objectPath)))
}

// Reset borra todo lo guardado.
func (q *queryCache) Reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.entries = nil
}

type ctagResponse struct {
	Responses []struct {
		Propstats []struct {
			Status string `xml:"status"`
			Prop   struct {
				CTag      string `xml:"http://calendarserver.org/ns/ getctag"`
				SyncToken string `xml:"DAV: sync-token"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// CTag devuelve una etiqueta que cambia cada vez que cambia la colección, o ""
// si el servidor no la da.
func (c *Client) CTag(ctx context.Context, collection string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", c.abs(collection), strings.NewReader(ctagBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Header.Set("Depth", "0")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		if err := statusError(resp.StatusCode); err != nil {
			return "", err
		}
		return "", nil
	}
	var ms ctagResponse
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&ms); err != nil {
		return "", nil
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstats {
			if !strings.Contains(ps.Status, " 200 ") {
				continue
			}
			if v := strings.TrimSpace(ps.Prop.CTag); v != "" {
				return "ctag:" + v, nil
			}
			if v := strings.TrimSpace(ps.Prop.SyncToken); v != "" {
				return "sync:" + v, nil
			}
		}
	}
	return "", nil
}
