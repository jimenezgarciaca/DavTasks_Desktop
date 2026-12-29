// Package contacts lee y edita contactos vCard (3.0 y 4.0) por líneas: las
// líneas que la app no edita se escriben tal como llegaron.
package contacts

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// line es una propiedad del vCard ya desplegada.
type line struct {
	raw    string // texto original, plegado tal como llegó (sin el salto final)
	group  string
	name   string // en mayúsculas
	params []param
	value  string // sin desescapar
}

type param struct {
	name   string // en mayúsculas
	values []string
}

// card es un vCard como lista de líneas, sin BEGIN ni END.
type card struct {
	lines []*line
}

var errNotVCard = errors.New("no es un contacto vCard")

// parseCard lee un único VCARD. Las líneas que no se entienden se conservan.
func parseCard(data string) (*card, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	data = strings.ReplaceAll(data, "\r\n", "\n")
	var logical []string // texto original de cada línea lógica, con sus pliegues
	for _, l := range strings.Split(data, "\n") {
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(logical) > 0 {
			logical[len(logical)-1] += "\r\n" + l
			continue
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		logical = append(logical, l)
	}
	c := &card{}
	state := 0 // 0 antes de BEGIN, 1 dentro, 2 tras END
	for _, raw := range logical {
		unfolded := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n ", ""), "\r\n\t", "")
		ln := parseLine(unfolded)
		ln.raw = raw
		switch {
		case ln.name == "BEGIN" && strings.EqualFold(ln.value, "VCARD"):
			if state != 0 {
				return nil, errors.New("hay más de un contacto en el mismo recurso")
			}
			state = 1
		case ln.name == "END" && strings.EqualFold(ln.value, "VCARD"):
			if state != 1 {
				return nil, errNotVCard
			}
			state = 2
		case state == 1:
			c.lines = append(c.lines, ln)
		case state == 2:
			return nil, errors.New("hay más de un contacto en el mismo recurso")
		}
	}
	if state != 2 {
		return nil, errNotVCard
	}
	return c, nil
}

// parseLine separa grupo, nombre, parámetros y valor. Los valores entre
// comillas de los parámetros pueden llevar ';', ':' y ','.
func parseLine(s string) *line {
	ln := &line{}
	i, inQuote := 0, false
	for ; i < len(s); i++ {
		ch := s[i]
		if ch == '"' {
			inQuote = !inQuote
		}
		if ch == ':' && !inQuote {
			break
		}
	}
	head := s[:i]
	if i < len(s) {
		ln.value = s[i+1:]
	}
	parts := splitOutsideQuotes(head, ';')
	name := parts[0]
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		ln.group, name = name[:dot], name[dot+1:]
	}
	ln.name = strings.ToUpper(strings.TrimSpace(name))
	for _, p := range parts[1:] {
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			// vCard 2.1: TYPE sin nombre.
			k, v = "TYPE", p
		}
		var vals []string
		for _, x := range splitOutsideQuotes(v, ',') {
			x = strings.Trim(x, `"`)
			if strings.EqualFold(strings.TrimSpace(k), "TYPE") {
				// TYPE="cell,voice" son dos valores.
				vals = append(vals, strings.Split(x, ",")...)
				continue
			}
			vals = append(vals, x)
		}
		ln.params = append(ln.params, param{name: strings.ToUpper(strings.TrimSpace(k)), values: vals})
	}
	return ln
}

func splitOutsideQuotes(s string, sep byte) []string {
	var out []string
	start, inQuote := 0, false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQuote = !inQuote
		case sep:
			if !inQuote {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

func (l *line) param(name string) []string {
	for _, p := range l.params {
		if p.name == name {
			return p.values
		}
	}
	return nil
}

// types devuelve los valores de TYPE en minúsculas.
func (l *line) types() []string {
	var out []string
	for _, p := range l.params {
		if p.name == "TYPE" {
			for _, v := range p.values {
				out = append(out, strings.ToLower(strings.TrimSpace(v)))
			}
		}
	}
	return out
}

// unescape desescapa un valor de texto.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func escape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "\r\n", `\n`, "\n", `\n`, ";", `\;`, ",", `\,`)
	return r.Replace(s)
}

// components separa un valor estructurado (N, ADR, ORG) por los ';' sin escapar
// y desescapa cada parte.
func components(v string) []string {
	var out []string
	start := 0
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' {
			i++
			continue
		}
		if v[i] == ';' {
			out = append(out, unescape(v[start:i]))
			start = i + 1
		}
	}
	return append(out, unescape(v[start:]))
}

func joinComponents(parts []string) string {
	esc := make([]string, len(parts))
	for i, p := range parts {
		esc[i] = escape(p)
	}
	return strings.Join(esc, ";")
}

// format escribe una línea nueva o modificada, plegada a 75 octetos.
func (l *line) format() string {
	var b strings.Builder
	if l.group != "" {
		b.WriteString(l.group + ".")
	}
	b.WriteString(l.name)
	for _, p := range l.params {
		b.WriteString(";" + p.name + "=")
		for i, v := range p.values {
			if i > 0 {
				b.WriteByte(',')
			}
			if strings.ContainsAny(v, `;:,`) {
				v = `"` + strings.ReplaceAll(v, `"`, "") + `"`
			}
			b.WriteString(v)
		}
	}
	b.WriteString(":" + l.value)
	return fold(b.String())
}

func fold(s string) string {
	if len(s) <= 75 {
		return s
	}
	var b strings.Builder
	limit := 75
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		b.WriteString(s[:cut] + "\r\n ")
		s = s[cut:]
		limit = 74
	}
	b.WriteString(s)
	return b.String()
}

// encode escribe el vCard: las líneas sin tocar con su texto original.
func (c *card) encode() string {
	var b strings.Builder
	b.WriteString("BEGIN:VCARD\r\n")
	for _, l := range c.lines {
		if l.raw == "" {
			l.raw = l.format()
		}
		b.WriteString(l.raw + "\r\n")
	}
	b.WriteString("END:VCARD\r\n")
	return b.String()
}

func (c *card) first(name string) *line {
	for _, l := range c.lines {
		if l.name == name {
			return l
		}
	}
	return nil
}

func (c *card) all(name string) []*line {
	var out []*line
	for _, l := range c.lines {
		if l.name == name {
			out = append(out, l)
		}
	}
	return out
}

func (c *card) version() string {
	if l := c.first("VERSION"); l != nil {
		return strings.TrimSpace(l.value)
	}
	return ""
}

func (c *card) remove(target *line) {
	for i, l := range c.lines {
		if l == target {
			c.lines = append(c.lines[:i], c.lines[i+1:]...)
			return
		}
	}
}

// insertAfter coloca una línea nueva tras la última del mismo nombre o, si no
// hay ninguna, al final.
func (c *card) insert(nl *line) {
	at := len(c.lines)
	for i, l := range c.lines {
		if l.name == nl.name {
			at = i + 1
		}
	}
	c.lines = append(c.lines, nil)
	copy(c.lines[at+1:], c.lines[at:])
	c.lines[at] = nl
}

// label devuelve la etiqueta personalizada del grupo (X-ABLabel), si la hay.
func (c *card) label(group string) *line {
	if group == "" {
		return nil
	}
	for _, l := range c.lines {
		if l.group == group && l.name == "X-ABLABEL" {
			return l
		}
	}
	return nil
}

// groupUsed indica si otra línea distinta de las etiquetas usa el grupo.
func (c *card) groupUsed(group string, except *line) bool {
	for _, l := range c.lines {
		if l != except && l.group == group && l.name != "X-ABLABEL" {
			return true
		}
	}
	return false
}
