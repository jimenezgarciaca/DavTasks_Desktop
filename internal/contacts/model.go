package contacts

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Entry es un correo, un teléfono o una dirección del contacto.
type Entry struct {
	ID    string `json:"id"`    // posición de la línea original; vacío si es nuevo
	Kind  string `json:"kind"`  // home, work, cell u other
	Label string `json:"label"` // texto que se muestra (etiqueta propia o tipo)
	Value string `json:"value"` // correo o teléfono

	// Solo direcciones.
	Street   string `json:"street,omitempty"`
	Locality string `json:"locality,omitempty"`
	Region   string `json:"region,omitempty"`
	Postal   string `json:"postal,omitempty"`
	Country  string `json:"country,omitempty"`
}

// Contact es lo que ve y edita la interfaz.
type Contact struct {
	Href      string  `json:"href"`
	Book      string  `json:"book"`
	UID       string  `json:"uid"`
	Name      string  `json:"name"` // FN
	Given     string  `json:"given"`
	Family    string  `json:"family"`
	Org       string  `json:"org"`
	Title     string  `json:"title"`
	Emails    []Entry `json:"emails"`
	Phones    []Entry `json:"phones"`
	Addresses []Entry `json:"addresses"`
	Birthday  string  `json:"birthday"` // dd/mm/aaaa o dd/mm
	Note      string  `json:"note"`
	ReadOnly  bool    `json:"readOnly"` // la libreta o el formato no permiten editarlo
	Photo     bool    `json:"photo"`    // tiene foto (se conserva, no se muestra)
}

var kinds = map[string]bool{"home": true, "work": true, "cell": true, "other": true}

// kindOf toma el tipo principal de los TYPE de la línea.
func kindOf(l *line, field string) string {
	t := l.types()
	has := func(x string) bool {
		for _, v := range t {
			if v == x {
				return true
			}
		}
		return false
	}
	switch {
	case field == "TEL" && (has("cell") || has("mobile") || has("iphone")):
		return "cell"
	case has("work"):
		return "work"
	case has("home"):
		return "home"
	}
	return "other"
}

var kindLabel = map[string]string{"home": "casa", "work": "trabajo", "cell": "móvil", "other": "otro"}
var emailLabel = map[string]string{"home": "personal", "work": "trabajo", "other": "otro", "cell": "otro"}

// appleLabel quita el envoltorio de las etiquetas estándar de Apple.
var appleLabel = regexp.MustCompile(`^_\$!<(.*)>!\$_$`)

func (c *card) entryLabel(l *line, field, kind string) string {
	if lb := c.label(l.group); lb != nil {
		v := unescape(lb.value)
		if m := appleLabel.FindStringSubmatch(v); m != nil {
			v = strings.ToLower(m[1])
		}
		if v != "" {
			return v
		}
	}
	for _, t := range l.types() {
		if t == "fax" {
			return "fax"
		}
	}
	if field == "EMAIL" {
		return emailLabel[kind]
	}
	return kindLabel[kind]
}

// read convierte el vCard en el contacto que ve la interfaz.
func read(href, book string, c *card) Contact {
	ct := Contact{Href: href, Book: book, Emails: []Entry{}, Phones: []Entry{}, Addresses: []Entry{}}
	v := c.version()
	ct.ReadOnly = v != "3.0" && v != "4.0"
	if l := c.first("UID"); l != nil {
		ct.UID = strings.TrimSpace(unescape(l.value))
	}
	if l := c.first("FN"); l != nil {
		ct.Name = unescape(l.value)
	}
	if l := c.first("N"); l != nil {
		n := components(l.value)
		ct.Family = at(n, 0)
		ct.Given = at(n, 1)
	}
	if l := c.first("ORG"); l != nil {
		ct.Org = at(components(l.value), 0)
	}
	if l := c.first("TITLE"); l != nil {
		ct.Title = unescape(l.value)
	}
	if l := c.first("NOTE"); l != nil {
		ct.Note = unescape(l.value)
	}
	if l := c.first("BDAY"); l != nil {
		ct.Birthday = readBirthday(l)
	}
	ct.Photo = c.first("PHOTO") != nil
	for i, l := range c.lines {
		id := strconv.Itoa(i)
		switch l.name {
		case "EMAIL", "TEL":
			k := kindOf(l, l.name)
			e := Entry{ID: id, Kind: k, Label: c.entryLabel(l, l.name, k), Value: unescape(l.value)}
			if l.name == "TEL" {
				e.Value = strings.TrimPrefix(e.Value, "tel:")
				ct.Phones = append(ct.Phones, e)
			} else {
				e.Value = strings.TrimPrefix(e.Value, "mailto:")
				ct.Emails = append(ct.Emails, e)
			}
		case "ADR":
			k := kindOf(l, "ADR")
			a := components(l.value)
			street := strings.TrimSpace(strings.Join(nonEmpty(at(a, 2), at(a, 1)), ", "))
			ct.Addresses = append(ct.Addresses, Entry{ID: id, Kind: k, Label: c.entryLabel(l, "ADR", k),
				Street: street, Locality: at(a, 3), Region: at(a, 4), Postal: at(a, 5), Country: at(a, 6)})
		}
	}
	if ct.Name == "" {
		ct.Name = displayName(ct)
	}
	return ct
}

func at(s []string, i int) string {
	if i < len(s) {
		return strings.TrimSpace(s[i])
	}
	return ""
}

func nonEmpty(xs ...string) []string {
	var out []string
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

// displayName da un nombre para mostrar cuando falta FN.
func displayName(ct Contact) string {
	if n := strings.TrimSpace(ct.Given + " " + ct.Family); n != "" {
		return n
	}
	if ct.Org != "" {
		return ct.Org
	}
	for _, e := range ct.Emails {
		if e.Value != "" {
			return e.Value
		}
	}
	for _, e := range ct.Phones {
		if e.Value != "" {
			return e.Value
		}
	}
	return ""
}

var (
	bdayFull  = regexp.MustCompile(`^(\d{4})-?(\d{2})-?(\d{2})`)
	bdayShort = regexp.MustCompile(`^--(\d{2})-?(\d{2})`)
	bdayInput = regexp.MustCompile(`^\s*(\d{1,2})[/.-](\d{1,2})(?:[/.-](\d{4}))?\s*$`)
)

func readBirthday(l *line) string {
	v := strings.TrimSpace(l.value)
	if m := bdayShort.FindStringSubmatch(v); m != nil {
		return m[2] + "/" + m[1]
	}
	if m := bdayFull.FindStringSubmatch(v); m != nil {
		if len(l.param("X-APPLE-OMIT-YEAR")) > 0 || m[1] == "1604" {
			return m[3] + "/" + m[2]
		}
		return m[3] + "/" + m[2] + "/" + m[1]
	}
	return v
}

// parseBirthday valida lo escrito: dd/mm o dd/mm/aaaa.
func parseBirthday(s string) (day, month, year int, err error) {
	m := bdayInput.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, 0, errors.New("cumpleaños no válido: escríbalo como 14/03 o 14/03/1980")
	}
	day, _ = strconv.Atoi(m[1])
	month, _ = strconv.Atoi(m[2])
	if m[3] != "" {
		year, _ = strconv.Atoi(m[3])
	}
	y := year
	if y == 0 {
		y = 2000 // bisiesto, para admitir el 29/02
	}
	if month < 1 || month > 12 || day < 1 || day > time.Date(y, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return 0, 0, 0, errors.New("cumpleaños no válido")
	}
	return day, month, year, nil
}

func birthdayValue(day, month, year int, v4 bool) string {
	switch {
	case year == 0 && v4:
		return fmt.Sprintf("--%02d%02d", month, day)
	case year == 0:
		return fmt.Sprintf("--%02d-%02d", month, day)
	case v4:
		return fmt.Sprintf("%04d%02d%02d", year, month, day)
	default:
		return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
	}
}
