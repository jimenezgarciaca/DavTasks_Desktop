package dav

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/carddav"
)

// Los contactos viajan como texto vCard sin interpretar: así se conserva
// tal cual todo lo que la app no edita (fotos, campos de otras apps, grupos,
// versión 3.0 o 4.0). El paquete contacts lo lee y lo modifica por líneas.

// AddressBook es una libreta de contactos del usuario.
type AddressBook struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	ReadOnly bool   `json:"readOnly"`
}

// Card es un recurso .vcf de una libreta, con su texto original.
type Card struct {
	Path string
	ETag string
	Data string
}

// ErrNoContacts indica que el servidor no ofrece libretas de contactos.
var ErrNoContacts = errors.New("el servidor no tiene libretas de contactos (CardDAV)")

const (
	maxCard    = 4 << 20  // un contacto, con foto
	maxCardSet = 96 << 20 // una libreta entera
	vcardType  = "text/vcard; charset=utf-8"
)

// AddressBooks localiza las libretas con el mismo principal que los calendarios.
func (c *Client) AddressBooks(ctx context.Context) ([]AddressBook, error) {
	if c.endpoint == "" {
		return nil, errors.New("sin conexión con el servidor")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	hc := webdav.HTTPClientWithBasicAuth(&http.Client{Timeout: timeout}, c.username, c.password)
	cc, err := carddav.NewClient(hc, c.endpoint)
	if err != nil {
		return nil, err
	}
	home, err := cc.FindAddressBookHomeSet(ctx, c.principal)
	if err != nil {
		if errors.Is(classify(err), ErrAuth) {
			return nil, ErrAuth
		}
		return nil, ErrNoContacts
	}
	books, err := cc.FindAddressBooks(ctx, home)
	if err != nil {
		return nil, classify(err)
	}
	out := make([]AddressBook, 0, len(books))
	for _, b := range books {
		name := strings.TrimSpace(b.Name)
		if name == "" {
			name = "Contactos"
		}
		out = append(out, AddressBook{Path: b.Path, Name: name, ReadOnly: b.ReadOnly})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

const cardQuery = `<?xml version="1.0" encoding="utf-8"?>
<C:addressbook-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:carddav"><D:prop><D:getetag/><C:address-data/></D:prop><C:filter/></C:addressbook-query>`

type cardMultistatus struct {
	Responses []struct {
		Href      string `xml:"DAV: href"`
		Propstats []struct {
			Status string `xml:"DAV: status"`
			Prop   struct {
				ETag string `xml:"DAV: getetag"`
				Data string `xml:"urn:ietf:params:xml:ns:carddav address-data"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

// hrefPath devuelve la ruta sin escapar de un href, absoluto o relativo.
func hrefPath(h string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(h))
	if err != nil || u.Path == "" {
		return "", errors.New("href no válido")
	}
	return u.Path, nil
}

// Cards descarga todos los contactos de una libreta. Las respuestas sin texto
// vCard se cuentan en skipped.
func (c *Client) Cards(ctx context.Context, book string) (cards []Card, skipped int, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "REPORT", c.abs(book), strings.NewReader(cardQuery))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Header.Set("Depth", "1")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		if err := statusError(resp.StatusCode); err != nil {
			return nil, 0, err
		}
		return nil, 0, fmt.Errorf("el servidor respondió %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCardSet+1))
	if err != nil {
		return nil, 0, err
	}
	if len(body) > maxCardSet {
		return nil, 0, errors.New("la libreta es demasiado grande para leerla de una vez")
	}
	var ms cardMultistatus
	if err := xml.Unmarshal(body, &ms); err != nil {
		return nil, 0, fmt.Errorf("respuesta del servidor ilegible: %w", err)
	}
	bookPath := strings.TrimSuffix(book, "/")
	for _, r := range ms.Responses {
		p, err := hrefPath(r.Href)
		if err != nil {
			skipped++
			continue
		}
		if strings.TrimSuffix(p, "/") == bookPath {
			continue
		}
		found := false
		for _, ps := range r.Propstats {
			if !strings.Contains(ps.Status, " 200") || strings.TrimSpace(ps.Prop.Data) == "" {
				continue
			}
			cards = append(cards, Card{Path: p, ETag: NormalizeETag(ps.Prop.ETag), Data: ps.Prop.Data})
			found = true
			break
		}
		if !found {
			skipped++
		}
	}
	return cards, skipped, nil
}

// GetCard descarga un contacto.
func (c *Client) GetCard(ctx context.Context, p string) (*Card, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.abs(p), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := statusError(resp.StatusCode); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxCard+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxCard {
		return nil, errors.New("el contacto es demasiado grande")
	}
	return &Card{Path: p, ETag: NormalizeETag(resp.Header.Get("ETag")), Data: string(b)}, nil
}

// PutCard guarda un contacto con las mismas reglas que Put: con etag vacío lo
// crea (If-None-Match: *) y con etag lo sustituye solo si no ha cambiado.
func (c *Client) PutCard(ctx context.Context, p, data, etag string) (*Card, error) {
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPut, c.abs(p), bytes.NewReader([]byte(data)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", vcardType)
	if etag == "" {
		req.Header.Set("If-None-Match", "*")
	} else {
		req.Header.Set("If-Match", QuoteETag(etag))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	if err := statusError(resp.StatusCode); err != nil {
		return nil, err
	}
	if newTag := NormalizeETag(resp.Header.Get("ETag")); newTag != "" {
		return &Card{Path: p, ETag: newTag, Data: data}, nil
	}
	return c.GetCard(ctx, p)
}

// CardPath construye la ruta de un contacto nuevo dentro de la libreta.
func CardPath(book, uid string) string {
	return strings.TrimSuffix(ObjectPath(book, uid), ".ics") + ".vcf"
}
