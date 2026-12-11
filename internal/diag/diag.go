// Package diag genera el informe de diagnóstico que exporta la app. No incluye
// la dirección del servidor, el usuario ni contenido de tareas o eventos.
package diag

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Log guarda los últimos errores, sin datos personales.
type Log struct {
	mu      sync.Mutex
	entries []string
}

// Add registra un evento. El texto no debe llevar direcciones, usuarios ni contenido.
func (l *Log) Add(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := time.Now().UTC().Format(time.RFC3339) + " " + fmt.Sprintf(format, args...)
	l.entries = append(l.entries, line)
	if len(l.entries) > 200 {
		l.entries = l.entries[len(l.entries)-200:]
	}
}

// Info son los datos del informe.
type Info struct {
	Version     string
	Scheme      string // http o https
	PrivateNet  bool
	Connected   bool
	TaskLists   int
	Calendars   int
	KeyringUsed bool
}

// Report devuelve el texto del informe.
func (l *Log) Report(i Info) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "Informe de diagnóstico de %s\n", i.Version)
	fmt.Fprintf(&b, "Generado: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "Sistema: %s/%s, Go %s\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	fmt.Fprintf(&b, "Conectado: %v\n", i.Connected)
	fmt.Fprintf(&b, "Protocolo: %s, red privada: %v\n", i.Scheme, i.PrivateNet)
	fmt.Fprintf(&b, "Contraseña en el llavero: %v\n", i.KeyringUsed)
	fmt.Fprintf(&b, "Listas de tareas: %d, calendarios: %d\n", i.TaskLists, i.Calendars)
	b.WriteString("\nÚltimos eventos:\n")
	if len(l.entries) == 0 {
		b.WriteString("(ninguno)\n")
	}
	for _, e := range l.entries {
		b.WriteString(e + "\n")
	}
	return b.String()
}
