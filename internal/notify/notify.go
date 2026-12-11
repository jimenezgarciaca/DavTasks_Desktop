// Package notify decide qué avisos mostrar y cuándo, con la app abierta.
//
// Cada minuto muestra las alarmas que han llegado desde la última
// comprobación. Cada cinco minutos (o al pedirlo) vuelve a leer el servidor.
// Una vez al día, a partir de las 9:00, muestra el resumen de tareas de hoy.
// Solo guarda en disco la hora de la última comprobación, la fecha del último
// resumen y si los avisos están activados: nunca títulos ni datos.
package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/alarms"
)

const (
	fileName = "avisos.json"
	// Tick es cada cuánto se comprueban las alarmas.
	Tick = time.Minute
	// Refresh es cada cuánto se vuelve a leer el servidor.
	Refresh = 5 * time.Minute
	// Horizon es cuánto por delante se calculan las alarmas.
	Horizon = 6 * time.Hour
	// MaxMissed limita cuánto se recupera de lo ocurrido con la app cerrada.
	MaxMissed = time.Hour
	// Group: con más avisos a la vez que esto, se agrupan en uno.
	Group = 3
	// SummaryHour es la hora del resumen diario de tareas.
	SummaryHour = 9
)

// State es lo que se guarda en disco.
type State struct {
	Enabled     bool      `json:"enabled"`
	LastCheck   time.Time `json:"lastCheck"`
	LastSummary string    `json:"lastSummary"` // AAAA-MM-DD
}

// Notice es lo que se muestra.
type Notice struct {
	ID    string
	Title string
	Body  string
}

// Source lee el servidor y devuelve las alarmas en (from, to].
type Source func(ctx context.Context, from, to time.Time) ([]alarms.Alarm, error)

// Summary devuelve el resumen de tareas de hoy; ok es false si no hay nada.
type Summary func(now time.Time) (n Notice, ok bool)

// Scheduler guarda el estado y decide.
type Scheduler struct {
	mu        sync.Mutex
	dir       string
	state     State
	source    Source
	summary   Summary
	send      func(Notice) error
	now       func() time.Time
	pending   []alarms.Alarm
	fired     map[string]bool
	lastLoad  time.Time
	loadedTo  time.Time
	forceLoad bool
	onLoaded  func()
}

// New crea el planificador y lee su estado. Por defecto, activado.
func New(dir string, source Source, summary Summary, send func(Notice) error) *Scheduler {
	s := &Scheduler{dir: dir, source: source, summary: summary, send: send, now: time.Now,
		fired: map[string]bool{}, state: State{Enabled: true}}
	if b, err := os.ReadFile(s.path()); err == nil {
		var st State
		if json.Unmarshal(b, &st) == nil {
			s.state = st
		}
	}
	return s
}

// OnLoaded se llama tras cada lectura correcta del servidor.
func (s *Scheduler) OnLoaded(f func()) { s.onLoaded = f }

func (s *Scheduler) path() string { return filepath.Join(s.dir, fileName) }

func (s *Scheduler) save() {
	if s.dir == "" {
		return
	}
	b, err := json.Marshal(s.state)
	if err != nil {
		return
	}
	_ = os.MkdirAll(s.dir, 0o700)
	tmp := s.path() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, s.path())
	}
}

// Enabled indica si los avisos están activados.
func (s *Scheduler) Enabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Enabled
}

// SetEnabled activa o desactiva los avisos. Al activarlos no se recupera lo
// que sonó mientras estaban desactivados.
func (s *Scheduler) SetEnabled(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on && !s.state.Enabled {
		s.state.LastCheck = s.now()
	}
	s.state.Enabled = on
	s.save()
}

// RequestRefresh hace que la siguiente comprobación lea el servidor.
func (s *Scheduler) RequestRefresh() {
	s.mu.Lock()
	s.forceLoad = true
	s.mu.Unlock()
}

// Run comprueba cada minuto hasta que se cancela el contexto. La primera
// comprobación es inmediata.
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(Tick)
	defer t.Stop()
	for {
		s.Step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Step hace una comprobación. Exportado para las pruebas.
func (s *Scheduler) Step(ctx context.Context) {
	s.mu.Lock()
	now := s.now()
	enabled := s.state.Enabled
	from := s.state.LastCheck
	if from.IsZero() || now.Sub(from) > MaxMissed {
		from = now.Add(-MaxMissed)
	}
	if from.After(now) {
		from = now
	}
	needLoad := s.forceLoad || s.lastLoad.IsZero() || now.Sub(s.lastLoad) >= Refresh || now.Add(Tick).After(s.loadedTo)
	s.forceLoad = false
	s.mu.Unlock()

	if needLoad && s.source != nil {
		to := now.Add(Horizon)
		list, err := s.source(ctx, from, to)
		s.mu.Lock()
		if err == nil {
			s.pending, s.lastLoad, s.loadedTo = list, now, to
		} else {
			// Sin servidor se siguen usando las alarmas ya leídas; se reintenta
			// en el siguiente minuto.
			s.forceLoad = true
		}
		s.mu.Unlock()
		if err == nil && s.onLoaded != nil {
			s.onLoaded()
		}
	}
	if !enabled {
		s.mu.Lock()
		s.state.LastCheck = now
		s.save()
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	var due []alarms.Alarm
	for _, a := range s.pending {
		if a.At.After(from) && !a.At.After(now) && !s.fired[a.Key] {
			due = append(due, a)
			s.fired[a.Key] = true
		}
	}
	// El registro de lo ya avisado solo necesita lo que aún puede volver a
	// entrar en la ventana.
	for _, a := range s.pending {
		if a.At.Before(now.Add(-2 * MaxMissed)) {
			delete(s.fired, a.Key)
		}
	}
	summaryDue := now.Hour() >= SummaryHour && s.state.LastSummary != now.Format("2006-01-02") && !s.lastLoad.IsZero()
	s.mu.Unlock()

	sort.Slice(due, func(i, j int) bool { return due[i].At.Before(due[j].At) })
	// Un aviso que el sistema rechaza no se repite: el fallo se ve en el
	// diagnóstico, y reintentarlo cada minuto sería peor.
	for _, n := range group(due) {
		_ = s.send(n)
	}
	if summaryDue && s.summary != nil {
		if n, ok := s.summary(now); ok {
			_ = s.send(n)
		}
		s.mu.Lock()
		s.state.LastSummary = now.Format("2006-01-02")
		s.mu.Unlock()
	}
	s.mu.Lock()
	s.state.LastCheck = now
	s.save()
	s.mu.Unlock()
}

// group convierte las alarmas en avisos; si son muchas a la vez, uno solo.
func group(due []alarms.Alarm) []Notice {
	if len(due) <= Group {
		out := make([]Notice, 0, len(due))
		for _, a := range due {
			out = append(out, Notice{ID: a.Key, Title: a.Title, Body: a.Body})
		}
		return out
	}
	titles := make([]string, 0, Group)
	for _, a := range due[:Group] {
		titles = append(titles, a.Title)
	}
	body := strings.Join(titles, " · ") + fmt.Sprintf(" y %d más", len(due)-Group)
	return []Notice{{ID: "grupo-" + due[0].Key, Title: fmt.Sprintf("%d avisos", len(due)), Body: body}}
}
