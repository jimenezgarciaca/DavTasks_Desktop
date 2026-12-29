// Package dav habla con el servidor CalDAV: descubre las colecciones del
// usuario, descarga los objetos y los guarda con control de concurrencia
// (If-Match / If-None-Match).
package dav

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
)

// ErrConflict indica que el objeto cambió en el servidor desde que se leyó (412).
var ErrConflict = errors.New("el elemento ha cambiado en el servidor")

// ErrAuth indica credenciales rechazadas (401 o 403).
var ErrAuth = errors.New("usuario o contraseña incorrectos")

// ErrNotFound indica que el objeto ya no existe en el servidor (404).
var ErrNotFound = errors.New("el elemento ya no existe en el servidor")

const timeout = 30 * time.Second

// Collection es un calendario o una lista de tareas del usuario.
type Collection struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Tasks  bool   `json:"tasks"`
	Events bool   `json:"events"`
}

// Object es un recurso .ics de una colección.
type Object struct {
	Path string
	ETag string
	Cal  *ical.Calendar
}

// Client es un cliente CalDAV con autenticación básica.
type Client struct {
	base     *url.URL // origen y ruta de entrada que dio el usuario
	username string
	password string
	http     *http.Client
	dav      *caldav.Client
	cache    queryCache
	endpoint  string // dirección en la que funcionó el descubrimiento
	principal string
}

// basicAuth añade la cabecera de autenticación a cada petición.
type basicAuth struct {
	user, pass string
	next       http.RoundTripper
}

func (b basicAuth) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.SetBasicAuth(b.user, b.pass)
	return b.next.RoundTrip(r)
}

// New crea el cliente. serverURL es la dirección que introduce el usuario.
func New(serverURL, username, password string) (*Client, error) {
	u, err := ParseServerURL(serverURL)
	if err != nil {
		return nil, err
	}
	hc := &http.Client{
		Timeout:   timeout,
		Transport: basicAuth{user: username, pass: password, next: http.DefaultTransport},
		// Las redirecciones se resuelven a mano en el descubrimiento.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	c := &Client{base: u, username: username, password: password, http: hc}
	return c, nil
}

// ParseServerURL valida la dirección del servidor: http o https, con host.
func ParseServerURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("la dirección debe empezar por http:// o https:// e incluir el servidor")
	}
	if u.User != nil {
		return nil, errors.New("la dirección no debe llevar usuario ni contraseña")
	}
	u.RawQuery, u.Fragment = "", ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

// abs convierte una ruta del servidor en URL absoluta.
func (c *Client) abs(p string) string {
	u := *c.base
	u.Path = p
	u.RawPath = ""
	return u.String()
}

// Discover localiza las colecciones del usuario con el descubrimiento estándar:
// current-user-principal, calendar-home-set y calendarios. Si la dirección es la
// raíz del servidor, prueba antes /.well-known/caldav.
func (c *Client) Discover(ctx context.Context) ([]Collection, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	endpoints := []string{c.base.String()}
	if c.base.Path == "/" {
		if loc, err := c.wellKnown(ctx); err == nil && loc != "" {
			endpoints = append([]string{loc}, endpoints...)
		}
	}

	var lastErr error
	for _, ep := range endpoints {
		cols, err := c.discoverAt(ctx, ep)
		if err == nil {
			return cols, nil
		}
		if errors.Is(err, ErrAuth) {
			return nil, err
		}
		lastErr = err
	}
	return nil, fmt.Errorf("no se encontraron calendarios en esa dirección (pruebe con la ruta /dav/ del servidor): %w", lastErr)
}

// wellKnown sigue a mano la redirección de /.well-known/caldav.
func (c *Client) wellKnown(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.abs("/.well-known/caldav"), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode > 399 {
		return "", nil
	}
	loc, err := resp.Location()
	if err != nil {
		return "", err
	}
	// Solo se sigue una redirección al mismo servidor.
	if loc.Host != c.base.Host || loc.Scheme != c.base.Scheme {
		return "", errors.New("redirección a otro servidor")
	}
	return loc.String(), nil
}

func (c *Client) discoverAt(ctx context.Context, endpoint string) ([]Collection, error) {
	hc := webdav.HTTPClientWithBasicAuth(&http.Client{Timeout: timeout}, c.username, c.password)
	dc, err := caldav.NewClient(hc, endpoint)
	if err != nil {
		return nil, err
	}
	principal, err := dc.FindCurrentUserPrincipal(ctx)
	if err != nil {
		return nil, classify(err)
	}
	home, err := dc.FindCalendarHomeSet(ctx, principal)
	if err != nil {
		return nil, classify(err)
	}
	cals, err := dc.FindCalendars(ctx, home)
	if err != nil {
		return nil, classify(err)
	}
	c.dav = dc
	c.endpoint, c.principal = endpoint, principal
	c.cache.Reset()
	return Classify(cals), nil
}

// Classify separa las colecciones por los componentes que admiten. Si el
// servidor no declara el conjunto, se supone que admite ambos.
func Classify(cals []caldav.Calendar) []Collection {
	out := make([]Collection, 0, len(cals))
	for _, cal := range cals {
		col := Collection{Path: cal.Path, Name: cal.Name, Color: cal.Color}
		if col.Name == "" {
			col.Name = path.Base(strings.TrimSuffix(cal.Path, "/"))
		}
		if len(cal.SupportedComponentSet) == 0 {
			col.Tasks, col.Events = true, true
		}
		for _, comp := range cal.SupportedComponentSet {
			switch strings.ToUpper(comp) {
			case ical.CompToDo:
				col.Tasks = true
			case ical.CompEvent:
				col.Events = true
			}
		}
		if col.Tasks || col.Events {
			out = append(out, col)
		}
	}
	return out
}

func classify(err error) error {
	msg := err.Error()
	if strings.Contains(msg, "401") || strings.Contains(msg, "403") {
		return ErrAuth
	}
	return err
}

// Query descarga todos los objetos de una colección que contienen el
// componente indicado (VTODO o VEVENT). Los objetos que no se pueden leer se
// cuentan en skipped.
func (c *Client) Query(ctx context.Context, collection, component string) (objs []Object, skipped int, err error) {
	return c.QueryRange(ctx, collection, component, time.Time{}, time.Time{})
}

// QueryRange es Query limitado a los objetos que tienen alguna ocurrencia en
// [start, end). Con los dos instantes a cero no se filtra.
func (c *Client) QueryRange(ctx context.Context, collection, component string, start, end time.Time) (objs []Object, skipped int, err error) {
	if c.dav == nil {
		return nil, 0, errors.New("sin conexión con el servidor")
	}
	ctag, cerr := c.CTag(ctx, collection)
	if cerr != nil {
		ctag = ""
	}
	if ctag != "" {
		if cached, sk, ok := c.cache.lookup(collection, component, start, end, ctag); ok {
			return append([]Object(nil), cached...), sk, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	q := &caldav.CalendarQuery{
		CompRequest: caldav.CalendarCompRequest{Name: ical.CompCalendar, AllProps: true, AllComps: true},
		CompFilter: caldav.CompFilter{
			Name:  ical.CompCalendar,
			Comps: []caldav.CompFilter{{Name: component, Start: start.UTC(), End: end.UTC()}},
		},
	}
	res, err := c.dav.QueryCalendar(ctx, collection, q)
	if err != nil {
		return nil, 0, classify(err)
	}
	for _, r := range res {
		if r.Data == nil {
			skipped++
			continue
		}
		objs = append(objs, Object{Path: r.Path, ETag: NormalizeETag(r.ETag), Cal: r.Data})
	}
	if ctag != "" {
		c.cache.store(collection, cacheEntry{component: component, start: start, end: end, ctag: ctag,
			objs: append([]Object(nil), objs...), skipped: skipped})
	}
	return objs, skipped, nil
}

// Get descarga un objeto.
func (c *Client) Get(ctx context.Context, p string) (*Object, error) {
	c.cache.forget(p)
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
	cal, err := ical.NewDecoder(io.LimitReader(resp.Body, 10<<20)).Decode()
	if err != nil {
		return nil, fmt.Errorf("respuesta del servidor ilegible: %w", err)
	}
	return &Object{Path: p, ETag: NormalizeETag(resp.Header.Get("ETag")), Cal: cal}, nil
}

// Put guarda un objeto. Con etag vacío lo crea y falla si ya existe
// (If-None-Match: *); con etag lo sustituye solo si no ha cambiado (If-Match).
// Si el servidor no devuelve ETag (sabre/dav no lo hace cuando modifica el
// objeto al guardarlo), vuelve a leerlo y devuelve la versión del servidor.
func (c *Client) Put(ctx context.Context, p string, cal *ical.Calendar, etag string) (*Object, error) {
	c.cache.forget(p)
	var buf bytes.Buffer
	if err := ical.NewEncoder(&buf).Encode(cal); err != nil {
		return nil, fmt.Errorf("no se pudo preparar el elemento: %w", err)
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPut, c.abs(p), &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/calendar; charset=utf-8")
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
		return &Object{Path: p, ETag: newTag, Cal: cal}, nil
	}
	return c.Get(ctx, p)
}

// Delete borra un objeto si no ha cambiado (If-Match).
func (c *Client) Delete(ctx context.Context, p, etag string) error {
	c.cache.forget(p)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.abs(p), nil)
	if err != nil {
		return err
	}
	if etag != "" {
		req.Header.Set("If-Match", QuoteETag(etag))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return statusError(resp.StatusCode)
}

func statusError(code int) error {
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusPreconditionFailed:
		return ErrConflict
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return ErrAuth
	case code == http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("el servidor respondió %d", code)
	}
}

// NormalizeETag quita comillas y el prefijo de ETag débil.
func NormalizeETag(etag string) string {
	etag = strings.TrimSpace(etag)
	etag = strings.TrimPrefix(etag, "W/")
	return strings.Trim(etag, `"`)
}

// QuoteETag devuelve el ETag entre comillas para If-Match.
func QuoteETag(etag string) string {
	return `"` + NormalizeETag(etag) + `"`
}

// ObjectPath construye la ruta de un objeto nuevo dentro de la colección. El
// UID lo genera la app y solo tiene caracteres seguros en una URL.
func ObjectPath(collection, uid string) string {
	if !strings.HasSuffix(collection, "/") {
		collection += "/"
	}
	return collection + uid + ".ics"
}
