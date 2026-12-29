package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/alarms"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/appinfo"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/config"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/contacts"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/dav"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/diag"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/events"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/netcheck"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/notify"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/quickadd"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/subs"
	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/tasks"
)

// App expone a la interfaz los métodos de Go. Todo lo que se añada aquí queda
// al alcance del código JavaScript de la ventana.
type App struct {
	ctx context.Context

	mu          sync.Mutex
	store       *config.Store
	cfg         config.Config
	client      *dav.Client
	collections []dav.Collection
	remembered  bool
	loc         *time.Location
	log         diag.Log
	tasks       *tasks.Service
	events      *events.Service
	contacts    *contacts.Service
	books       []dav.AddressBook
	address     string // correo del usuario en el servidor, para invitar
	subs        *subs.Manager
	sched       *notify.Scheduler
	notifyOK    bool
	stop        context.CancelFunc
}

// NewApp crea la aplicación.
func NewApp() *App {
	return &App{loc: time.Local}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	store, err := config.DefaultStore()
	if err != nil {
		a.log.Add("sin directorio de configuración: %v", err)
		return
	}
	a.store = store
	if m, err := subs.New(store.Dir, config.KeyringSecrets{}, nil); err != nil {
		a.log.Add("suscripciones ilegibles")
		a.subs = m
	} else {
		a.subs = m
	}
	a.startNotifications(ctx, store.Dir)
	cfg, err := store.Load()
	if err != nil {
		a.log.Add("configuración ilegible")
		return
	}
	a.cfg = cfg
}

// onSecondInstance trae al frente la ventana abierta cuando se lanza la app otra vez.
func (a *App) onSecondInstance(_ options.SecondInstanceData) {
	if a.ctx == nil {
		return
	}
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}

// Version devuelve el nombre y la versión para mostrarlos en la interfaz.
func (a *App) Version() string {
	return appinfo.Display()
}

// SetTimeZone recibe la zona horaria IANA del sistema, que la interfaz obtiene
// del navegador (en Windows Go no la conoce por su nombre).
func (a *App) SetTimeZone(name string) {
	loc, err := time.LoadLocation(name)
	if err != nil {
		a.log.Add("zona horaria no reconocida")
		return
	}
	a.mu.Lock()
	a.loc = loc
	a.mu.Unlock()
}

// Status es el estado de la conexión que ve la interfaz.
type Status struct {
	Configured  bool             `json:"configured"`
	Connected   bool             `json:"connected"`
	ServerURL   string           `json:"serverURL"`
	Username    string           `json:"username"`
	Remembered  bool             `json:"remembered"`
	Warning     string           `json:"warning"`
	Collections []dav.Collection `json:"collections"`
}

func (a *App) status() Status {
	return Status{
		Configured:  a.cfg.ServerURL != "",
		Connected:   a.client != nil,
		ServerURL:   a.cfg.ServerURL,
		Username:    a.cfg.Username,
		Remembered:  a.remembered,
		Warning:     netcheck.HTTPWarning(a.cfg.ServerURL, netcheck.DefaultResolver),
		Collections: a.collections,
	}
}

// Start intenta conectar con la configuración y la contraseña guardadas.
func (a *App) Start() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.ServerURL == "" || a.client != nil {
		return a.status()
	}
	pass, err := config.LoadPassword(a.cfg)
	if err != nil {
		a.log.Add("llavero no disponible: %v", errKind(err))
	}
	if pass == "" {
		return a.status()
	}
	a.remembered = true
	if err := a.connectLocked(a.cfg, pass); err != nil {
		a.log.Add("conexión automática fallida: %s", errKind(err))
	}
	return a.status()
}

// CheckURL valida la dirección y devuelve el aviso de http:// si procede.
func (a *App) CheckURL(raw string) (string, error) {
	u, err := dav.ParseServerURL(raw)
	if err != nil {
		return "", err
	}
	return netcheck.HTTPWarning(u.String(), netcheck.DefaultResolver), nil
}

// Connect comprueba las credenciales con el descubrimiento de colecciones y,
// si funcionan, guarda la configuración y, si se pide, la contraseña en el llavero.
func (a *App) Connect(serverURL, username, password string, remember bool) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	u, err := dav.ParseServerURL(serverURL)
	if err != nil {
		return a.status(), err
	}
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return a.status(), errors.New("falta el usuario o la contraseña")
	}
	cfg := config.Config{ServerURL: u.String(), Username: username}
	if err := a.connectLocked(cfg, password); err != nil {
		a.log.Add("conexión fallida: %s", errKind(err))
		return a.status(), userError(err)
	}
	if a.store != nil {
		if err := a.store.Save(cfg); err != nil {
			a.log.Add("no se pudo guardar la configuración")
		}
	}
	if old := a.cfg; old != cfg {
		_ = config.DeletePassword(old)
	}
	a.cfg = cfg
	a.remembered = false
	if remember {
		if err := config.SavePassword(cfg, password); err != nil {
			a.log.Add("llavero no disponible: %s", errKind(err))
			st := a.status()
			st.Warning = strings.TrimSpace(st.Warning + " No se ha podido guardar la contraseña en el llavero del sistema: habrá que escribirla al abrir la app.")
			return st, nil
		}
		a.remembered = true
	} else {
		_ = config.DeletePassword(cfg)
	}
	return a.status(), nil
}

func (a *App) connectLocked(cfg config.Config, password string) error {
	c, err := dav.New(cfg.ServerURL, cfg.Username, password)
	if err != nil {
		return err
	}
	cols, err := c.Discover(a.ctxOrBackground())
	if err != nil {
		return err
	}
	a.client, a.collections = c, cols
	a.tasks = tasks.NewService(c, a.location)
	a.events = events.NewService(c, a.location)
	// Sin correo en el servidor la app funciona igual, pero no puede invitar.
	a.address = ""
	if addr, err := c.UserAddress(a.ctxOrBackground()); err != nil {
		a.log.Add("correo del usuario no leído: %s", errKind(err))
	} else {
		a.address = addr
	}
	a.events.SetAddress(a.address)
	a.contacts, a.books = contacts.NewService(c), nil
	a.log.Add("conectado: %d listas de tareas, %d calendarios", count(cols, true), count(cols, false))
	return nil
}

// Refresh vuelve a descubrir las colecciones.
func (a *App) Refresh() (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == nil {
		return a.status(), errors.New("sin conexión con el servidor")
	}
	cols, err := a.client.Discover(a.ctxOrBackground())
	if err != nil {
		a.log.Add("actualización fallida: %s", errKind(err))
		return a.status(), userError(err)
	}
	a.collections = cols
	if a.sched != nil {
		a.sched.RequestRefresh()
	}
	return a.status(), nil
}

// Forget borra la configuración y la contraseña guardadas y desconecta.
func (a *App) Forget() (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var errs []error
	if err := config.DeletePassword(a.cfg); err != nil {
		errs = append(errs, errors.New("no se pudo borrar la contraseña del llavero"))
	}
	if a.store != nil {
		if err := a.store.Delete(); err != nil {
			errs = append(errs, errors.New("no se pudo borrar la configuración"))
		}
	}
	a.cfg, a.client, a.collections, a.remembered, a.tasks, a.events = config.Config{}, nil, nil, false, nil, nil
	a.contacts, a.books, a.address = nil, nil, ""
	a.log.Add("conexión olvidada")
	return a.status(), errors.Join(errs...)
}

// ExportDiagnostics guarda el informe de diagnóstico donde elija el usuario.
// Devuelve la ruta, o "" si se cancela.
func (a *App) ExportDiagnostics() (string, error) {
	a.mu.Lock()
	info := diag.Info{
		Version:     appinfo.Display(),
		Connected:   a.client != nil,
		TaskLists:   count(a.collections, true),
		Calendars:   count(a.collections, false),
		KeyringUsed: a.remembered,
	}
	if u, err := url.Parse(a.cfg.ServerURL); err == nil {
		info.Scheme = u.Scheme
		info.PrivateNet = netcheck.HTTPWarning("http://"+u.Host, netcheck.DefaultResolver) == ""
	}
	report := a.log.Report(info)
	a.mu.Unlock()

	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Guardar informe de diagnóstico",
		DefaultFilename: "davtasks-desktop-diagnostico.txt",
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, []byte(report), 0o600); err != nil {
		return "", errors.New("no se pudo guardar el informe")
	}
	return path, nil
}

func (a *App) ctxOrBackground() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func count(cols []dav.Collection, tasks bool) int {
	n := 0
	for _, c := range cols {
		if (tasks && c.Tasks) || (!tasks && c.Events) {
			n++
		}
	}
	return n
}

// errKind resume un error sin direcciones ni usuarios, para el diagnóstico.
func errKind(err error) string {
	var netErr net.Error
	switch {
	case err == nil:
		return "sin error"
	case errors.Is(err, dav.ErrAuth):
		return "credenciales rechazadas"
	case errors.Is(err, dav.ErrConflict):
		return "conflicto de versión"
	case errors.Is(err, dav.ErrNotFound):
		return "no encontrado"
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		return "tiempo de espera agotado"
	case errors.As(err, &netErr):
		return "error de red"
	default:
		return "error del servidor o de formato"
	}
}

// userError traduce los errores de red a un mensaje para el usuario.
func userError(err error) error {
	var netErr net.Error
	switch {
	case errors.Is(err, dav.ErrAuth):
		return dav.ErrAuth
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		return errors.New("el servidor no responde; compruebe la dirección y la conexión (Tailscale)")
	case errors.As(err, &netErr):
		return errors.New("no se puede llegar al servidor; compruebe la dirección y la conexión (Tailscale)")
	default:
		return err
	}
}

func (a *App) location() *time.Location {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loc
}

// collection devuelve la colección conocida con esa ruta. La interfaz solo
// puede trabajar con colecciones que ha devuelto el descubrimiento.
func (a *App) collection(path string, wantTasks bool) (dav.Collection, error) {
	for _, c := range a.collections {
		if c.Path == path && ((wantTasks && c.Tasks) || (!wantTasks && c.Events)) {
			return c, nil
		}
	}
	return dav.Collection{}, errors.New("colección desconocida; sincronice")
}

func (a *App) taskService() (*tasks.Service, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tasks == nil {
		return nil, errors.New("sin conexión con el servidor")
	}
	return a.tasks, nil
}

// TaskPage es el resultado de leer una lista.
type TaskPage struct {
	Tasks   []tasks.Task `json:"tasks"`
	Skipped int          `json:"skipped"`
}

// LoadTasks lee las tareas de una lista.
func (a *App) LoadTasks(list string) (TaskPage, error) {
	a.mu.Lock()
	_, err := a.collection(list, true)
	a.mu.Unlock()
	if err != nil {
		return TaskPage{}, err
	}
	svc, err := a.taskService()
	if err != nil {
		return TaskPage{}, err
	}
	ts, skipped, err := svc.Load(a.ctxOrBackground(), list)
	if err != nil {
		a.log.Add("lectura de tareas fallida: %s", errKind(err))
		return TaskPage{}, userError(err)
	}
	if skipped > 0 {
		a.log.Add("%d recursos de tareas ilegibles", skipped)
	}
	return TaskPage{Tasks: ts, Skipped: skipped}, nil
}

// SaveTask crea o guarda una tarea.
func (a *App) SaveTask(t tasks.Task) (tasks.Task, error) {
	a.mu.Lock()
	_, err := a.collection(t.List, true)
	a.mu.Unlock()
	if err != nil {
		return tasks.Task{}, err
	}
	svc, err := a.taskService()
	if err != nil {
		return tasks.Task{}, err
	}
	t.Tags = tasks.CanonicalTags(t.Tags, svc.Tags())
	out, err := svc.Save(a.ctxOrBackground(), t)
	if err != nil {
		a.log.Add("guardado de tarea fallido: %s", errKind(err))
		return tasks.Task{}, userError(err)
	}
	return out, nil
}

// ToggleTask completa o reabre una tarea.
func (a *App) ToggleTask(href string) (tasks.ToggleResult, error) {
	svc, err := a.taskService()
	if err != nil {
		return tasks.ToggleResult{}, err
	}
	res, err := svc.Toggle(a.ctxOrBackground(), href)
	if err != nil {
		a.log.Add("completar tarea fallido: %s", errKind(err))
		return res, userError(err)
	}
	return res, nil
}

// DeleteTask borra una tarea y sus subtareas.
func (a *App) DeleteTask(href string) (int, error) {
	svc, err := a.taskService()
	if err != nil {
		return 0, err
	}
	n, err := svc.Delete(a.ctxOrBackground(), href)
	if err != nil {
		a.log.Add("borrado de tarea fallido: %s", errKind(err))
		return n, userError(err)
	}
	return n, nil
}

// PlanCleanup relee la lista y dice qué completadas se borrarían (1 o 3 meses).
func (a *App) PlanCleanup(list string, months int) (tasks.CleanupPlan, error) {
	a.mu.Lock()
	_, err := a.collection(list, true)
	a.mu.Unlock()
	if err != nil {
		return tasks.CleanupPlan{}, err
	}
	svc, err := a.taskService()
	if err != nil {
		return tasks.CleanupPlan{}, err
	}
	p, err := svc.PlanCleanup(a.ctxOrBackground(), list, months)
	if err != nil {
		a.log.Add("cálculo de limpieza fallido: %s", errKind(err))
		return tasks.CleanupPlan{}, userError(err)
	}
	return p, nil
}

// CleanupTasks borra las completadas confirmadas que siguen en el plan.
func (a *App) CleanupTasks(list string, months int, hrefs []string) (tasks.CleanupResult, error) {
	a.mu.Lock()
	_, err := a.collection(list, true)
	a.mu.Unlock()
	if err != nil {
		return tasks.CleanupResult{}, err
	}
	svc, err := a.taskService()
	if err != nil {
		return tasks.CleanupResult{}, err
	}
	res, err := svc.Cleanup(a.ctxOrBackground(), list, months, hrefs)
	a.log.Add("limpieza de completadas: %d borradas, %d fallidas", res.Deleted, res.Failed)
	if err != nil {
		return res, userError(err)
	}
	return res, nil
}

// PreviewQuickAdd interpreta el texto de alta rápida sin crear nada.
func (a *App) PreviewQuickAdd(text string) []quickadd.Result {
	now := time.Now().In(a.location())
	var known []tasks.TagCount
	if svc, err := a.taskService(); err == nil {
		known = svc.Tags()
	}
	var out []quickadd.Result
	for _, line := range quickadd.SplitLines(text) {
		r := quickadd.Parse(line, now)
		r.Tags = tasks.CanonicalTags(r.Tags, known)
		out = append(out, r)
	}
	return out
}

// ListTags devuelve las etiquetas usadas en las listas leídas, por uso.
func (a *App) ListTags() []tasks.TagCount {
	svc, err := a.taskService()
	if err != nil {
		return []tasks.TagCount{}
	}
	return svc.Tags()
}

// QuickAddResult resume un alta rápida.
type QuickAddResult struct {
	Created  int      `json:"created"`
	Warnings []string `json:"warnings"`
}

// QuickAdd crea una tarea por línea con la sintaxis de DavTasks.
func (a *App) QuickAdd(text, list string) (QuickAddResult, error) {
	res := QuickAddResult{Warnings: []string{}}
	lines := quickadd.SplitLines(text)
	if len(lines) > quickadd.MaxLines {
		return res, errors.New("demasiadas líneas: como máximo 100 tareas de una vez")
	}
	a.mu.Lock()
	_, err := a.collection(list, true)
	cols := append([]dav.Collection(nil), a.collections...)
	a.mu.Unlock()
	if err != nil {
		return res, err
	}
	svc, err := a.taskService()
	if err != nil {
		return res, err
	}
	now := time.Now().In(a.location())
	known := svc.Tags()
	for _, line := range lines {
		r := quickadd.Parse(line, now)
		r.Tags = tasks.CanonicalTags(r.Tags, known)
		if strings.TrimSpace(r.Title) == "" {
			res.Warnings = append(res.Warnings, "Línea sin título: "+line)
			continue
		}
		target := list
		if r.List != "" {
			found := false
			for _, c := range cols {
				if c.Tasks && strings.EqualFold(c.Name, r.List) {
					target, found = c.Path, true
					break
				}
			}
			if !found {
				res.Warnings = append(res.Warnings, "No existe la lista «"+r.List+"»; «"+r.Title+"» se crea en la lista actual")
			}
		}
		t := tasks.Task{List: target, Title: r.Title, Tags: r.Tags, RRule: r.RRule, RepeatFrom: "due",
			Due: tasks.DateValue{Date: r.Date, Time: r.Time}}
		if r.Priority != nil {
			t.Priority = *r.Priority
		}
		if _, err := svc.Save(a.ctxOrBackground(), t); err != nil {
			a.log.Add("alta rápida fallida: %s", errKind(err))
			return res, userError(err)
		}
		res.Created++
	}
	return res, nil
}

func (a *App) eventService() (*events.Service, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.events == nil {
		return nil, errors.New("sin conexión con el servidor")
	}
	return a.events, nil
}

// parseRange acepta las fechas que envía el calendario (RFC 3339 o fecha).
func parseRange(v string, loc *time.Location) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", v, loc); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02", v, loc)
}

// EventPage es el resultado de leer un intervalo.
type EventPage struct {
	Events   []events.Event `json:"events"`
	Skipped  int            `json:"skipped"`
	Warnings []string       `json:"warnings"`
}

// LoadEvents lee las ocurrencias de los calendarios en [from, to).
func (a *App) LoadEvents(calendars []string, from, to string) (EventPage, error) {
	loc := a.location()
	start, err1 := parseRange(from, loc)
	end, err2 := parseRange(to, loc)
	if err1 != nil || err2 != nil {
		return EventPage{}, errors.New("intervalo de fechas no válido")
	}
	var davCals, subCals []string
	a.mu.Lock()
	for _, c := range calendars {
		if strings.HasPrefix(c, subs.Prefix) {
			if a.subs == nil || !a.subs.Has(c) {
				a.mu.Unlock()
				return EventPage{}, errors.New("suscripción desconocida")
			}
			subCals = append(subCals, c)
			continue
		}
		if _, err := a.collection(c, false); err != nil {
			a.mu.Unlock()
			return EventPage{}, err
		}
		davCals = append(davCals, c)
	}
	a.mu.Unlock()
	evs, skipped := []events.Event{}, 0
	if len(davCals) > 0 {
		svc, err := a.eventService()
		if err != nil {
			return EventPage{}, err
		}
		evs, skipped, err = svc.Load(a.ctxOrBackground(), davCals, start, end)
		if err != nil {
			a.log.Add("lectura de eventos fallida: %s", errKind(err))
			return EventPage{}, userError(err)
		}
	}
	page := EventPage{Events: evs, Skipped: skipped, Warnings: []string{}}
	for _, id := range subCals {
		sevs, sk, err := a.subscriptionEvents(id, start, end)
		if err != nil {
			a.log.Add("suscripción no actualizada: %s", errKind(err))
			page.Warnings = append(page.Warnings, a.subscriptionName(id)+": "+err.Error())
		}
		page.Events = append(page.Events, sevs...)
		page.Skipped += sk
	}
	if page.Skipped > 0 {
		a.log.Add("%d recursos de eventos ilegibles", page.Skipped)
	}
	return page, nil
}

func (a *App) subscriptionName(id string) string {
	for _, s := range a.subs.List() {
		if s.ID == id {
			return s.Name
		}
	}
	return "Suscripción"
}

// subscriptionEvents expande los eventos de una suscripción. Si la descarga
// falla pero hay copia anterior, devuelve la copia y el error.
func (a *App) subscriptionEvents(id string, from, to time.Time) ([]events.Event, int, error) {
	cals, ferr := a.subs.Calendars(a.ctxOrBackground(), id)
	loc := a.location()
	var out []events.Event
	skipped := 0
	for i, cal := range cals {
		href := fmt.Sprintf("%s/%d", id, i)
		evs, err := events.Expand(href, id, cal, from, to, loc)
		if err != nil {
			skipped++
			continue
		}
		for j := range evs {
			evs[j].ReadOnly = true
		}
		out = append(out, evs...)
	}
	return out, skipped, ferr
}

// ListSubscriptions devuelve las suscripciones guardadas (sin la dirección).
func (a *App) ListSubscriptions() []subs.Subscription {
	if a.subs == nil {
		return []subs.Subscription{}
	}
	return a.subs.List()
}

// AddSubscription comprueba la dirección y guarda la suscripción.
func (a *App) AddSubscription(name, url, color string) (subs.Subscription, error) {
	if a.subs == nil {
		return subs.Subscription{}, errors.New("no hay directorio de configuración")
	}
	s, err := a.subs.Add(a.ctxOrBackground(), name, url, color)
	if err != nil {
		a.log.Add("alta de suscripción fallida: %s", errKind(err))
		return s, err
	}
	a.log.Add("suscripción añadida")
	return s, nil
}

// RemoveSubscription borra una suscripción y su dirección del llavero.
func (a *App) RemoveSubscription(id string) error {
	if a.subs == nil {
		return nil
	}
	return a.subs.Remove(id)
}

// RefreshSubscriptions hace que la siguiente lectura vuelva a descargarlas.
func (a *App) RefreshSubscriptions() {
	if a.subs != nil {
		a.subs.Invalidate()
	}
}

// SaveEvent crea o guarda un evento, una serie o una ocurrencia.
func (a *App) SaveEvent(e events.Edit) error {
	a.mu.Lock()
	_, err := a.collection(e.Calendar, false)
	a.mu.Unlock()
	if err != nil {
		return err
	}
	svc, err := a.eventService()
	if err != nil {
		return err
	}
	if err := svc.Save(a.ctxOrBackground(), e); err != nil {
		a.log.Add("guardado de evento fallido: %s", errKind(err))
		return userError(err)
	}
	return nil
}

// OwnAddress devuelve el correo del usuario en el servidor, o "" si no tiene:
// entonces no se puede invitar a nadie.
func (a *App) OwnAddress() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.address
}

// DeleteEvent borra una serie o una ocurrencia.
func (a *App) DeleteEvent(href, scope, recurrenceID string) error {
	svc, err := a.eventService()
	if err != nil {
		return err
	}
	if err := svc.Delete(a.ctxOrBackground(), href, scope, recurrenceID); err != nil {
		a.log.Add("borrado de evento fallido: %s", errKind(err))
		return userError(err)
	}
	return nil
}

// --- Avisos ---

// startNotifications prepara los avisos del sistema y arranca el planificador.
func (a *App) startNotifications(ctx context.Context, dir string) {
	if err := runtime.InitializeNotifications(ctx); err != nil {
		a.log.Add("avisos del sistema no disponibles: %s", errKind(err))
	} else {
		a.notifyOK = true
	}
	a.sched = notify.New(dir, a.collectAlarms, a.todaySummary, a.sendNotice)
	a.sched.OnLoaded(func() { runtime.EventsEmit(ctx, "sincronizado") })
	runCtx, cancel := context.WithCancel(ctx)
	a.stop = cancel
	go a.sched.Run(runCtx)
}

func (a *App) shutdown(ctx context.Context) {
	if a.stop != nil {
		a.stop()
	}
	if a.notifyOK {
		runtime.CleanupNotifications(ctx)
	}
}

// collectAlarms lee del servidor las tareas y los eventos y devuelve los
// avisos en (from, to]. Las suscripciones no avisan.
func (a *App) collectAlarms(ctx context.Context, from, to time.Time) ([]alarms.Alarm, error) {
	a.mu.Lock()
	ts, es := a.tasks, a.events
	var lists, cals []string
	for _, c := range a.collections {
		if c.Tasks {
			lists = append(lists, c.Path)
		}
		if c.Events {
			cals = append(cals, c.Path)
		}
	}
	a.mu.Unlock()
	if ts == nil || es == nil {
		return nil, errors.New("sin conexión")
	}
	for _, l := range lists {
		if _, _, err := ts.Load(ctx, l); err != nil {
			a.log.Add("avisos: lectura de tareas fallida: %s", errKind(err))
			return nil, err
		}
	}
	out := ts.Alarms(from, to)
	evs, err := es.Alarms(ctx, cals, from, to)
	if err != nil {
		a.log.Add("avisos: lectura de eventos fallida: %s", errKind(err))
		return nil, err
	}
	return append(out, evs...), nil
}

func (a *App) todaySummary(now time.Time) (notify.Notice, bool) {
	a.mu.Lock()
	ts := a.tasks
	a.mu.Unlock()
	if ts == nil {
		return notify.Notice{}, false
	}
	r := ts.DueToday(now)
	if r.Count == 0 {
		return notify.Notice{}, false
	}
	title := fmt.Sprintf("Tareas para hoy: %d", r.Count)
	if r.Overdue > 0 {
		title += fmt.Sprintf(" (%d vencidas)", r.Overdue)
	}
	body := strings.Join(r.Titles, " · ")
	if r.Count > len(r.Titles) {
		body += fmt.Sprintf(" y %d más", r.Count-len(r.Titles))
	}
	return notify.Notice{ID: "resumen-" + now.Format("2006-01-02"), Title: title, Body: body}, true
}

// sendNotice muestra un aviso. El identificador es un resumen del interno,
// para no dejar rutas del servidor en el registro de avisos del sistema.
func (a *App) sendNotice(n notify.Notice) error {
	if !a.notifyOK || a.ctx == nil {
		return errors.New("avisos no disponibles")
	}
	sum := sha256.Sum256([]byte(n.ID))
	err := runtime.SendNotification(a.ctx, runtime.NotificationOptions{
		ID:    hex.EncodeToString(sum[:8]),
		Title: n.Title,
		Body:  n.Body,
	})
	if err != nil {
		a.log.Add("aviso no mostrado: %s", errKind(err))
	}
	return err
}

// NotifyStatus es lo que la interfaz enseña en Ajustes.
type NotifyStatus struct {
	Enabled   bool `json:"enabled"`
	Available bool `json:"available"`
}

// NotificationStatus dice si los avisos están activados y disponibles.
func (a *App) NotificationStatus() NotifyStatus {
	if a.sched == nil {
		return NotifyStatus{}
	}
	return NotifyStatus{Enabled: a.sched.Enabled(), Available: a.notifyOK}
}

// SetNotifications activa o desactiva los avisos.
func (a *App) SetNotifications(on bool) NotifyStatus {
	if a.sched != nil {
		a.sched.SetEnabled(on)
	}
	return a.NotificationStatus()
}

// TestNotification muestra un aviso de prueba.
func (a *App) TestNotification() error {
	if err := a.sendNotice(notify.Notice{ID: "prueba", Title: "DavTasks Desktop", Body: "Los avisos funcionan."}); err != nil {
		return errors.New("el sistema no ha mostrado el aviso")
	}
	return nil
}

// --- Contactos (CardDAV) ---
// Los contactos son datos de terceros: ni nombres ni direcciones van al
// registro de diagnóstico, solo recuentos y tipos de error.

// ListAddressBooks localiza las libretas de contactos del usuario.
func (a *App) ListAddressBooks() ([]dav.AddressBook, error) {
	a.mu.Lock()
	c := a.client
	a.mu.Unlock()
	if c == nil {
		return nil, errors.New("sin conexión con el servidor")
	}
	books, err := c.AddressBooks(a.ctxOrBackground())
	if err != nil {
		a.log.Add("libretas no disponibles: %s", errKind(err))
		return nil, userError(err)
	}
	a.mu.Lock()
	a.books = books
	a.mu.Unlock()
	return books, nil
}

func (a *App) book(path string) (dav.AddressBook, *contacts.Service, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.contacts == nil {
		return dav.AddressBook{}, nil, errors.New("sin conexión con el servidor")
	}
	for _, b := range a.books {
		if b.Path == path {
			return b, a.contacts, nil
		}
	}
	return dav.AddressBook{}, nil, errors.New("libreta desconocida; sincronice")
}

// ContactPage es el resultado de leer una libreta.
type ContactPage struct {
	Contacts []contacts.Contact `json:"contacts"`
	Skipped  int                `json:"skipped"`
}

// LoadContacts lee una libreta entera.
func (a *App) LoadContacts(book string) (ContactPage, error) {
	b, svc, err := a.book(book)
	if err != nil {
		return ContactPage{}, err
	}
	cs, skipped, err := svc.Load(a.ctxOrBackground(), b.Path, b.ReadOnly)
	if err != nil {
		a.log.Add("lectura de contactos fallida: %s", errKind(err))
		return ContactPage{}, userError(err)
	}
	if skipped > 0 {
		a.log.Add("contactos ilegibles: %d", skipped)
	}
	return ContactPage{Contacts: cs, Skipped: skipped}, nil
}

// SaveContact crea (Href vacío) o guarda un contacto.
func (a *App) SaveContact(c contacts.Contact) (contacts.Contact, error) {
	a.mu.Lock()
	svc := a.contacts
	a.mu.Unlock()
	if svc == nil {
		return contacts.Contact{}, errors.New("sin conexión con el servidor")
	}
	if c.Href == "" {
		b, _, err := a.book(c.Book)
		if err != nil {
			return contacts.Contact{}, err
		}
		if b.ReadOnly {
			return contacts.Contact{}, errors.New("la libreta es de solo lectura")
		}
	}
	out, err := svc.Save(a.ctxOrBackground(), c)
	if err != nil {
		a.log.Add("guardado de contacto fallido: %s", errKind(err))
		return contacts.Contact{}, userError(err)
	}
	return out, nil
}

// DeleteContact borra un contacto si no ha cambiado en el servidor.
func (a *App) DeleteContact(href string) error {
	a.mu.Lock()
	svc := a.contacts
	a.mu.Unlock()
	if svc == nil {
		return errors.New("sin conexión con el servidor")
	}
	if err := svc.Delete(a.ctxOrBackground(), href); err != nil {
		a.log.Add("borrado de contacto fallido: %s", errKind(err))
		return userError(err)
	}
	return nil
}
