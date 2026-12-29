package contacts

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

const prodID = "-//DavTasks Desktop//ES"

// newCard crea un vCard 3.0 vacío con su UID.
func newCard(uid string) *card {
	c := &card{}
	c.lines = append(c.lines,
		&line{name: "VERSION", value: "3.0"},
		&line{name: "PRODID", value: escape(prodID)},
		&line{name: "UID", value: escape(uid)},
	)
	return c
}

func clean(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r", "")) }

// setText cambia una propiedad de texto simple solo si el valor cambia.
func (c *card) setText(name, old, value string) {
	value = clean(value)
	if value == clean(old) {
		return
	}
	l := c.first(name)
	switch {
	case value == "" && l != nil:
		c.remove(l)
	case value == "":
	case l != nil:
		l.value, l.raw = escape(value), ""
	default:
		c.insert(&line{name: name, value: escape(value)})
	}
}

// apply aplica los cambios de ed sobre el vCard, a partir del contacto leído
// antes (orig). Lo que no cambia no se toca.
func apply(c *card, orig, ed Contact, now time.Time) error {
	v4 := c.version() == "4.0"
	// Los ID son posiciones de las líneas al leer: se resuelven antes de cambiar nada.
	byID := map[string]*line{}
	for i, l := range c.lines {
		byID[strconv.Itoa(i)] = l
	}
	ed.Given, ed.Family, ed.Org, ed.Title = clean(ed.Given), clean(ed.Family), clean(ed.Org), clean(ed.Title)
	name := displayName(ed)
	if name == "" {
		return errors.New("el contacto necesita al menos un nombre, una empresa, un correo o un teléfono")
	}
	nameChanged := ed.Given != clean(orig.Given) || ed.Family != clean(orig.Family)

	// N: se conservan el segundo nombre, el tratamiento y el sufijo.
	if nameChanged || c.first("N") == nil {
		l := c.first("N")
		parts := make([]string, 5)
		if l != nil {
			copy(parts, components(l.value))
		}
		parts[0], parts[1] = ed.Family, ed.Given
		if l == nil {
			l = &line{name: "N"}
			c.insert(l)
		}
		l.value, l.raw = joinComponents(parts), ""
	}
	// FN (obligatorio) se calcula de nuevo solo si cambia algo de lo que sale:
	// así se respeta el nombre mostrado que haya puesto otra app.
	if l := c.first("FN"); l == nil {
		c.insert(&line{name: "FN", value: escape(name)})
	} else if nameChanged || (ed.Given == "" && ed.Family == "" && ed.Org != clean(orig.Org)) {
		l.value, l.raw = escape(name), ""
	}

	// ORG: solo se edita la empresa; los departamentos se conservan.
	if ed.Org != clean(orig.Org) {
		l := c.first("ORG")
		switch {
		case ed.Org == "" && l != nil:
			parts := components(l.value)
			if len(nonEmpty(parts[1:]...)) == 0 {
				c.remove(l)
			} else {
				parts[0] = ""
				l.value, l.raw = joinComponents(parts), ""
			}
		case ed.Org == "":
		case l != nil:
			parts := components(l.value)
			parts[0] = ed.Org
			l.value, l.raw = joinComponents(parts), ""
		default:
			c.insert(&line{name: "ORG", value: escape(ed.Org)})
		}
	}
	c.setText("TITLE", orig.Title, ed.Title)
	c.setText("NOTE", orig.Note, ed.Note)

	if err := c.applyBirthday(orig.Birthday, ed.Birthday, v4); err != nil {
		return err
	}
	if err := c.applyEntries("EMAIL", orig.Emails, ed.Emails, byID, v4); err != nil {
		return err
	}
	if err := c.applyEntries("TEL", orig.Phones, ed.Phones, byID, v4); err != nil {
		return err
	}
	if err := c.applyEntries("ADR", orig.Addresses, ed.Addresses, byID, v4); err != nil {
		return err
	}

	rev := now.UTC().Format("20060102T150405Z")
	if l := c.first("REV"); l != nil {
		l.value, l.params, l.raw = rev, nil, ""
	} else {
		c.insert(&line{name: "REV", value: rev})
	}
	return nil
}

func (c *card) applyBirthday(old, value string, v4 bool) error {
	value = clean(value)
	if value == clean(old) {
		return nil
	}
	l := c.first("BDAY")
	if value == "" {
		if l != nil {
			c.remove(l)
		}
		return nil
	}
	d, m, y, err := parseBirthday(value)
	if err != nil {
		return err
	}
	if l == nil {
		l = &line{name: "BDAY"}
		c.insert(l)
	}
	var keep []param
	for _, p := range l.params {
		if p.name != "VALUE" && p.name != "X-APPLE-OMIT-YEAR" {
			keep = append(keep, p)
		}
	}
	l.params, l.value, l.raw = keep, birthdayValue(d, m, y, v4), ""
	return nil
}

func entryChanged(field string, a, b Entry) bool {
	if a.Kind != b.Kind {
		return true
	}
	if field == "ADR" {
		return clean(a.Street) != clean(b.Street) || clean(a.Locality) != clean(b.Locality) ||
			clean(a.Region) != clean(b.Region) || clean(a.Postal) != clean(b.Postal) || clean(a.Country) != clean(b.Country)
	}
	return clean(a.Value) != clean(b.Value)
}

func entryEmpty(field string, e Entry) bool {
	if field == "ADR" {
		return len(nonEmpty(e.Street, e.Locality, e.Region, e.Postal, e.Country)) == 0
	}
	return clean(e.Value) == ""
}

// setKind cambia el tipo principal y deja los demás valores de TYPE (pref,
// internet, voice...). La etiqueta propia del grupo, si la había, se quita.
func (c *card) setKind(l *line, field, kind string, v4 bool) {
	var vals []string
	for _, t := range l.types() {
		if !kinds[t] && t != "mobile" && t != "iphone" {
			vals = append(vals, t)
		}
	}
	if kind != "other" || field == "TEL" {
		k := kind
		if kind == "other" {
			k = "voice"
		}
		vals = append([]string{k}, vals...)
	}
	if !v4 {
		for i := range vals {
			vals[i] = strings.ToUpper(vals[i])
		}
	}
	var ps []param
	for _, p := range l.params {
		if p.name != "TYPE" {
			ps = append(ps, p)
		}
	}
	if len(vals) > 0 {
		ps = append(ps, param{name: "TYPE", values: vals})
	}
	l.params = ps
	if lb := c.label(l.group); lb != nil {
		c.remove(lb)
		if !c.groupUsed(l.group, l) {
			l.group = ""
		}
	}
}

func (c *card) applyEntries(field string, old, ed []Entry, byID map[string]*line, v4 bool) error {
	origByID := map[string]Entry{}
	for _, e := range old {
		origByID[e.ID] = e
	}
	lineByID := map[string]*line{}
	for id, l := range byID {
		if l.name == field {
			lineByID[id] = l
		}
	}
	keep := map[*line]bool{}
	for _, e := range ed {
		if !kinds[e.Kind] {
			e.Kind = "other"
		}
		if field == "EMAIL" && e.Kind == "cell" {
			e.Kind = "other"
		}
		if entryEmpty(field, e) {
			continue
		}
		if field == "EMAIL" && !strings.Contains(clean(e.Value), "@") {
			return errors.New("correo no válido: " + clean(e.Value))
		}
		l := lineByID[e.ID]
		if l == nil || keep[l] {
			nl := &line{name: field}
			c.setKind(nl, field, e.Kind, v4)
			nl.value = entryValue(field, e, nil)
			c.insert(nl)
			continue
		}
		keep[l] = true
		if o, ok := origByID[e.ID]; ok && !entryChanged(field, o, e) {
			continue
		}
		if o := origByID[e.ID]; o.Kind != e.Kind {
			c.setKind(l, field, e.Kind, v4)
		}
		l.value, l.raw = entryValue(field, e, l), ""
	}
	for _, l := range lineByID {
		if keep[l] {
			continue
		}
		c.remove(l)
		if l.group != "" && !c.groupUsed(l.group, nil) {
			if lb := c.label(l.group); lb != nil {
				c.remove(lb)
			}
		}
	}
	return nil
}

func entryValue(field string, e Entry, old *line) string {
	switch field {
	case "ADR":
		parts := make([]string, 7)
		if old != nil {
			copy(parts, components(old.value))
		}
		parts[1], parts[2] = "", clean(e.Street)
		parts[3], parts[4], parts[5], parts[6] = clean(e.Locality), clean(e.Region), clean(e.Postal), clean(e.Country)
		return joinComponents(parts)
	case "TEL":
		v := clean(e.Value)
		if old != nil && strings.HasPrefix(old.value, "tel:") {
			return "tel:" + strings.ReplaceAll(v, " ", "")
		}
		return escape(v)
	}
	v := clean(e.Value)
	if old != nil && strings.HasPrefix(old.value, "mailto:") {
		return "mailto:" + v
	}
	return escape(v)
}
