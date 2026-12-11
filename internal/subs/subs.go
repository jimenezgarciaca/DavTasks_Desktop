// Package subs gestiona suscripciones de solo lectura a calendarios iCal
// publicados en una URL (festivos, calendarios compartidos por enlace).
//
// El nombre y el color van en un fichero del usuario; la URL, en el llavero,
// porque suele llevar un token secreto.
package subs

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-ical"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/netcheck"
)

const (
	fileName = "suscripciones.json"
	// Prefix distingue las suscripciones de las colecciones del servidor.
	Prefix = "sub:"
	// MaxBytes limita el tamaño del fichero descargado.
	MaxBytes = 20 << 20
	// MaxEvents limita los VEVENT que se leen de una suscripción.
	MaxEvents = 50000
	// MaxSubscriptions limita cuántas suscripciones se guardan.
	MaxSubscriptions = 30
	// TTL es cuánto vale la copia descargada antes de volver a pedirla.
	TTL = 30 * time.Minute
	// maxURL cabe en el llavero de Windows (2560 bytes por credencial).
	maxURL = 2000
)

// Subscription es lo que se guarda en disco y se enseña en la interfaz.
type Subscription struct {
	ID    string `json:"id"` // Prefix + identificador aleatorio
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Secrets guarda las URL. En la app es el llavero; en pruebas, memoria.
type Secrets interface {
	Set(id, url string) error
	Get(id string) (string, error)
	Delete(id string) error
}

type entry struct {
	fetched time.Time
	cals    []*ical.Calendar // un recurso por UID
	err     error
}

// Manager guarda la lista, descarga y mantiene la copia en memoria.
type Manager struct {
	mu      sync.Mutex
	dir     string
	secrets Secrets
	client  *http.Client
	resolve netcheck.Resolver
	now     func() time.Time
	list    []Subscription
	cache   map[string]*entry
}

// New crea el gestor y lee la lista guardada en dir.
func New(dir string, secrets Secrets, client *http.Client) (*Manager, error) {
	if client == nil {
		client = DefaultClient()
	}
	m := &Manager{dir: dir, secrets: secrets, client: client, resolve: netcheck.DefaultResolver,
		now: time.Now, cache: map[string]*entry{}}
	b, err := os.ReadFile(m.path())
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m.list); err != nil {
		return m, errors.New("el fichero de suscripciones está dañado")
	}
	return m, nil
}

// DefaultClient descarga con tiempo límite, sin cookies y sin pasar de https
// a http en una redirección.
func DefaultClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("demasiadas redirecciones")
			}
			if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return errors.New("redirección de https a http rechazada")
			}
			return nil
		},
	}
}

func (m *Manager) path() string { return filepath.Join(m.dir, fileName) }

func (m *Manager) save() error {
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m.list, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.path() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path())
}

// List devuelve las suscripciones guardadas.
func (m *Manager) List() []Subscription {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Subscription{}, m.list...)
}

// Has indica si el identificador es de una suscripción guardada.
func (m *Manager) Has(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.find(id) >= 0
}

func (m *Manager) find(id string) int {
	for i, s := range m.list {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// Normalize valida la URL: webcal pasa a https, y http solo se admite si el
// destino está en una red privada (Tailscale o LAN).
func Normalize(ctx context.Context, raw string, resolve netcheck.Resolver) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > maxURL {
		return "", errors.New("la dirección es demasiado larga")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("dirección no válida")
	}
	switch strings.ToLower(u.Scheme) {
	case "webcal", "webcals", "https":
		u.Scheme = "https"
	case "http":
		if !private(ctx, u.Hostname(), resolve) {
			return "", errors.New("use https: http solo se admite en la red privada")
		}
	default:
		return "", errors.New("la dirección debe empezar por https:// o webcal://")
	}
	u.Fragment = ""
	return u.String(), nil
}

func private(ctx context.Context, host string, resolve netcheck.Resolver) bool {
	if a, err := netip.ParseAddr(host); err == nil {
		return netcheck.IsPrivateAddr(a)
	}
	if resolve == nil {
		return false
	}
	addrs, err := resolve(ctx, host)
	if err != nil || len(addrs) == 0 {
		return false
	}
	for _, a := range addrs {
		if !netcheck.IsPrivateAddr(a) {
			return false
		}
	}
	return true
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return Prefix + fmt.Sprintf("%x", b)
}

// Add descarga la URL para comprobarla y, si es un calendario, la guarda.
func (m *Manager) Add(ctx context.Context, name, raw, color string) (Subscription, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 200 {
		return Subscription{}, errors.New("ponga un nombre a la suscripción")
	}
	u, err := Normalize(ctx, raw, m.resolve)
	if err != nil {
		return Subscription{}, err
	}
	m.mu.Lock()
	n := len(m.list)
	m.mu.Unlock()
	if n >= MaxSubscriptions {
		return Subscription{}, errors.New("demasiadas suscripciones")
	}
	cals, err := m.fetch(ctx, u)
	if err != nil {
		return Subscription{}, err
	}
	s := Subscription{ID: newID(), Name: name, Color: color}
	if err := m.secrets.Set(s.ID, u); err != nil {
		return Subscription{}, errors.New("no se pudo guardar la dirección en el llavero")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = append(m.list, s)
	if err := m.save(); err != nil {
		m.list = m.list[:len(m.list)-1]
		_ = m.secrets.Delete(s.ID)
		return Subscription{}, errors.New("no se pudo guardar la suscripción")
	}
	m.cache[s.ID] = &entry{fetched: m.now(), cals: cals}
	return s, nil
}

// Remove borra la suscripción y su URL del llavero.
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.find(id)
	if i < 0 {
		return nil
	}
	m.list = append(m.list[:i], m.list[i+1:]...)
	delete(m.cache, id)
	err := m.save()
	if derr := m.secrets.Delete(id); derr != nil && err == nil {
		err = errors.New("no se pudo borrar la dirección del llavero")
	}
	return err
}

// Invalidate hace que la siguiente lectura vuelva a descargar.
func (m *Manager) Invalidate() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.cache {
		e.fetched = time.Time{}
	}
}

// Calendars devuelve los recursos de una suscripción, descargándolos si la
// copia ha caducado. Si la descarga falla y había copia, se usa la copia y se
// devuelve también el error.
func (m *Manager) Calendars(ctx context.Context, id string) ([]*ical.Calendar, error) {
	m.mu.Lock()
	e := m.cache[id]
	fresh := e != nil && !e.fetched.IsZero() && m.now().Sub(e.fetched) < TTL
	known := m.find(id) >= 0
	m.mu.Unlock()
	if !known {
		return nil, errors.New("suscripción desconocida")
	}
	if fresh {
		return e.cals, e.err
	}
	u, err := m.secrets.Get(id)
	if err != nil {
		return nil, errors.New("no se encuentra la dirección en el llavero")
	}
	cals, err := m.fetch(ctx, u)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		if e != nil && e.cals != nil {
			e.fetched, e.err = m.now(), err
			return e.cals, err
		}
		m.cache[id] = &entry{fetched: m.now(), err: err}
		return nil, err
	}
	m.cache[id] = &entry{fetched: m.now(), cals: cals}
	return cals, nil
}

// fetch descarga y separa los eventos por UID. Los mensajes de error no
// incluyen la URL.
func (m *Manager) fetch(ctx context.Context, u string) ([]*ical.Calendar, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errors.New("dirección no válida")
	}
	req.Header.Set("Accept", "text/calendar, */*;q=0.5")
	resp, err := m.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			if ue.Timeout() {
				return nil, errors.New("el servidor del calendario no responde")
			}
			return nil, fmt.Errorf("no se pudo descargar el calendario: %w", ue.Err)
		}
		return nil, errors.New("no se pudo descargar el calendario")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("el servidor del calendario respondió %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return nil, errors.New("descarga interrumpida")
	}
	if len(body) > MaxBytes {
		return nil, errors.New("el calendario es demasiado grande")
	}
	return Split(body)
}

// Split lee un fichero iCalendar y devuelve un VCALENDAR por cada UID, con
// sus VTIMEZONE, como si fuera un recurso CalDAV.
func Split(body []byte) ([]*ical.Calendar, error) {
	cal, err := ical.NewDecoder(strings.NewReader(string(body))).Decode()
	if err != nil {
		return nil, errors.New("la dirección no devuelve un calendario iCal válido")
	}
	var zones []*ical.Component
	byUID := map[string]*ical.Calendar{}
	var order []string
	n := 0
	for _, c := range cal.Children {
		switch c.Name {
		case ical.CompTimezone:
			zones = append(zones, c)
		case ical.CompEvent:
			n++
			if n > MaxEvents {
				return nil, errors.New("el calendario tiene demasiados eventos")
			}
			uid := ""
			if p := c.Props.Get(ical.PropUID); p != nil {
				uid = p.Value
			}
			if uid == "" {
				uid = fmt.Sprintf("sin-uid-%d", n)
			}
			r, ok := byUID[uid]
			if !ok {
				r = ical.NewCalendar()
				r.Props = cal.Props
				byUID[uid] = r
				order = append(order, uid)
			}
			r.Children = append(r.Children, c)
		}
	}
	out := make([]*ical.Calendar, 0, len(order))
	for _, uid := range order {
		r := byUID[uid]
		r.Children = append(append([]*ical.Component{}, zones...), r.Children...)
		out = append(out, r)
	}
	return out, nil
}
