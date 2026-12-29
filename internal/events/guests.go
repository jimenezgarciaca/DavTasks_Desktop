package events

import (
	"errors"
	"net/mail"
	"strings"
	"unicode"

	"github.com/emersion/go-ical"
)

// Las invitaciones las envía el servidor: al guardar un evento con ORGANIZER y
// ATTENDEE, manda un correo a cada invitado; al quitar uno o borrar el evento,
// una cancelación. La app solo escribe esas propiedades.

// MaxGuests limita los invitados de un evento.
const MaxGuests = 50

// Guest es un invitado.
type Guest struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	// Status es la respuesta: accepted, declined, tentative o "" (sin respuesta).
	Status string `json:"status"`
	// Failed indica que el servidor no pudo enviar el correo.
	Failed bool `json:"failed"`
}

// ErrInvited se devuelve al intentar cambiar un evento organizado por otro.
var ErrInvited = errors.New("el evento lo organiza otra persona: no se puede cambiar desde aquí")

func address(p *ical.Prop) string {
	v := strings.TrimSpace(p.Value)
	if len(v) > 7 && strings.EqualFold(v[:7], "mailto:") {
		v = v[7:]
	}
	return v
}

func organizer(comp *ical.Component) string {
	if p := comp.Props.Get(ical.PropOrganizer); p != nil {
		return address(p)
	}
	return ""
}

func guests(comp *ical.Component) []Guest {
	var out []Guest
	org := organizer(comp)
	for _, p := range comp.Props.Values(ical.PropAttendee) {
		mail := address(&p)
		// El organizador puede figurar también como asistente.
		if strings.EqualFold(mail, org) {
			continue
		}
		g := Guest{Email: mail, Name: p.Params.Get(ical.ParamCommonName)}
		switch s := strings.ToLower(p.Params.Get(ical.ParamParticipationStatus)); s {
		case "accepted", "declined", "tentative":
			g.Status = s
		}
		if c := p.Params.Get("SCHEDULE-STATUS"); strings.HasPrefix(c, "3") || strings.HasPrefix(c, "5") {
			g.Failed = true
		}
		out = append(out, g)
	}
	return out
}

func hasGuests(cal *ical.Calendar) bool {
	for _, c := range cal.Children {
		if c.Name == ical.CompEvent && len(guests(c)) > 0 {
			return true
		}
	}
	return false
}

// invited dice si el evento lo organiza alguien que no es me.
func invited(cal *ical.Calendar, me string) bool {
	for _, c := range cal.Children {
		if c.Name != ical.CompEvent {
			continue
		}
		// Sin asistentes el servidor no envía nada: el evento es uno normal.
		if len(c.Props.Values(ical.PropAttendee)) == 0 {
			continue
		}
		if o := organizer(c); o != "" && !strings.EqualFold(o, me) {
			return true
		}
	}
	return false
}

// cleanGuests valida los invitados y quita los repetidos y al propio usuario.
func cleanGuests(in []Guest, me string) ([]Guest, error) {
	var out []Guest
	seen := map[string]bool{strings.ToLower(me): true}
	for _, g := range in {
		email := strings.TrimSpace(g.Email)
		a, err := mail.ParseAddress(email)
		if err != nil || a.Address != email {
			return nil, errors.New("correo de invitado no válido: " + email)
		}
		if k := strings.ToLower(email); !seen[k] {
			seen[k] = true
			out = append(out, Guest{Email: email, Name: cleanName(g.Name)})
		}
	}
	if len(out) > MaxGuests {
		return nil, errors.New("demasiados invitados")
	}
	return out, nil
}

// cleanName quita lo que no cabe en un parámetro de iCalendar.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '"' || unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(strings.TrimSpace(s)); len(r) > 200 {
		return string(r[:200])
	} else {
		return string(r)
	}
}

// setGuests escribe los invitados en todas las partes del evento. De los que
// ya estaban conserva todo (respuesta, parámetros de otras apps).
func setGuests(cal *ical.Calendar, list []Guest, me string) error {
	if len(list) == 0 && !hasGuests(cal) {
		return nil
	}
	list, err := cleanGuests(list, me)
	if err != nil {
		return err
	}
	if len(list) > 0 && me == "" {
		return errors.New("el servidor no tiene un correo para su usuario: no puede enviar invitaciones")
	}
	for _, c := range cal.Children {
		if c.Name != ical.CompEvent {
			continue
		}
		prev := map[string]ical.Prop{}
		for _, p := range c.Props.Values(ical.PropAttendee) {
			prev[strings.ToLower(address(&p))] = p
		}
		c.Props.Del(ical.PropAttendee)
		if len(list) == 0 {
			c.Props.Del(ical.PropOrganizer)
			continue
		}
		if c.Props.Get(ical.PropOrganizer) == nil {
			c.Props.Set(&ical.Prop{Name: ical.PropOrganizer, Params: ical.Params{}, Value: "mailto:" + me})
		}
		if p, ok := prev[strings.ToLower(me)]; ok {
			c.Props.Add(&p)
		}
		for _, g := range list {
			if p, ok := prev[strings.ToLower(g.Email)]; ok {
				c.Props.Add(&p)
				continue
			}
			p := &ical.Prop{Name: ical.PropAttendee, Params: ical.Params{}, Value: "mailto:" + g.Email}
			if g.Name != "" {
				p.Params.Set(ical.ParamCommonName, g.Name)
			}
			p.Params.Set(ical.ParamCalendarUserType, "INDIVIDUAL")
			p.Params.Set(ical.ParamRole, "REQ-PARTICIPANT")
			p.Params.Set(ical.ParamParticipationStatus, "NEEDS-ACTION")
			p.Params.Set(ical.ParamRSVP, "TRUE")
			c.Props.Add(p)
		}
	}
	return nil
}
