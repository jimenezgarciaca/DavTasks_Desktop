package contacts

import (
	"strings"
	"testing"
	"time"
)

// Contacto 3.0 al estilo de DAVx5, con grupos, etiqueta propia, foto plegada,
// categorías y campos de otras apps. Datos inventados.
const davx5 = "BEGIN:VCARD\r\nVERSION:3.0\r\nPRODID:-//prueba//ES\r\nUID:abc-123\r\nFN:Lucía Martín\r\nN:Martín;Lucía;;Dra.;\r\n" +
	"ORG:Estudio Norte;Proyectos\r\nCATEGORIES:Familia,Amigos\r\nEMAIL;TYPE=INTERNET,WORK,PREF:lucia@example.com\r\n" +
	"item1.EMAIL;TYPE=INTERNET:otra@example.org\r\nitem1.X-ABLabel:club\r\nTEL;TYPE=CELL:+34 600 000 111\r\n" +
	"item2.TEL:+34 600 000 222\r\nitem2.X-ABLabel:_$!<HomeFAX>!$_\r\nADR;TYPE=HOME:;3.º B;Calle Ejemplo 12;Madrid;;28000;España\r\n" +
	"BDAY:1980-03-14\r\nNOTE:Curso de fotografía\\, nivel 2\\nMartes\r\nX-ANDROID-CUSTOM:vnd.android.cursor.item/nickname;Lu\r\n" +
	"PHOTO;ENCODING=b;TYPE=JPEG:QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVphYmNkZWZnaGlqa2xtbm9wcXJzdHV2d3h5ejAx\r\n MjM0NTY3ODk=\r\n" +
	"REV:20250101T000000Z\r\nEND:VCARD\r\n"

const v4 = "BEGIN:VCARD\nVERSION:4.0\nUID:urn:uuid:x1\nFN:Bruno Castro\nN:Castro;Bruno;;;\n" +
	"TEL;VALUE=uri;TYPE=\"cell,voice\":tel:+34600000333\nEMAIL;TYPE=home:bruno@example.net\nBDAY:--0521\nEND:VCARD\n"

var now = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func mustRead(t *testing.T, data string) (*card, Contact) {
	t.Helper()
	c, err := parseCard(data)
	if err != nil {
		t.Fatal(err)
	}
	return c, read("/ab/x.vcf", "/ab/", c)
}

func TestReadDAVx5(t *testing.T) {
	_, ct := mustRead(t, davx5)
	if ct.Name != "Lucía Martín" || ct.Given != "Lucía" || ct.Family != "Martín" || ct.Org != "Estudio Norte" {
		t.Fatalf("nombre: %+v", ct)
	}
	if ct.Birthday != "14/03/1980" || ct.Note != "Curso de fotografía, nivel 2\nMartes" || !ct.Photo || ct.ReadOnly {
		t.Fatalf("resto: %+v", ct)
	}
	if len(ct.Emails) != 2 || ct.Emails[0].Kind != "work" || ct.Emails[1].Label != "club" {
		t.Fatalf("correos: %+v", ct.Emails)
	}
	if len(ct.Phones) != 2 || ct.Phones[0].Label != "móvil" || ct.Phones[1].Label != "homefax" {
		t.Fatalf("teléfonos: %+v", ct.Phones)
	}
	a := ct.Addresses[0]
	if a.Street != "Calle Ejemplo 12, 3.º B" || a.Locality != "Madrid" || a.Postal != "28000" || a.Country != "España" || a.Label != "casa" {
		t.Fatalf("dirección: %+v", a)
	}
}

func TestUnchangedSaveKeepsLines(t *testing.T) {
	c, ct := mustRead(t, davx5)
	if err := apply(c, ct, ct, now); err != nil {
		t.Fatal(err)
	}
	out := c.encode()
	want := strings.Replace(davx5, "REV:20250101T000000Z", "REV:20261224T100000Z", 1)
	if out != want {
		t.Fatalf("sin cambios debe quedar igual salvo REV:\n%s", out)
	}
}

func TestEditKeepsWhatAppDoesNotEdit(t *testing.T) {
	c, ct := mustRead(t, davx5)
	ed := ct
	ed.Given = "Lucía Isabel"
	ed.Org = "Estudio Sur"
	ed.Emails = []Entry{ct.Emails[0], {ID: ct.Emails[1].ID, Kind: "home", Value: "otra@example.org"}, {Kind: "other", Value: "nueva@example.com"}}
	ed.Phones = []Entry{ct.Phones[0]} // se borra el fax con su etiqueta
	ed.Birthday = "14/03"
	ed.Note = "Una; dos, tres"
	if err := apply(c, ct, ed, now); err != nil {
		t.Fatal(err)
	}
	out := c.encode()
	for _, w := range []string{
		"N:Martín;Lucía Isabel;;Dra.;\r\n", "FN:Lucía Isabel Martín\r\n", "ORG:Estudio Sur;Proyectos\r\n",
		"CATEGORIES:Familia,Amigos\r\n", "EMAIL;TYPE=INTERNET,WORK,PREF:lucia@example.com\r\n",
		"EMAIL;TYPE=HOME,INTERNET:otra@example.org\r\n", "EMAIL:nueva@example.com\r\n", "TEL;TYPE=CELL:+34 600 000 111\r\n",
		"BDAY:--03-14\r\n", "NOTE:Una\\; dos\\, tres\r\n", "X-ANDROID-CUSTOM:vnd.android.cursor.item/nickname;Lu\r\n",
		"PHOTO;ENCODING=b;TYPE=JPEG:QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVphYmNkZWZnaGlqa2xtbm9wcXJzdHV2d3h5ejAx\r\n MjM0NTY3ODk=\r\n",
		"ADR;TYPE=HOME:;3.º B;Calle Ejemplo 12;Madrid;;28000;España\r\n",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("falta %q en\n%s", w, out)
		}
	}
	for _, no := range []string{"X-ABLabel", "item1.", "item2.", "+34 600 000 222"} {
		if strings.Contains(out, no) {
			t.Errorf("sobra %q en\n%s", no, out)
		}
	}
	// Se vuelve a leer igual.
	_, again := mustRead(t, out)
	if again.Note != "Una; dos, tres" || again.Birthday != "14/03" || len(again.Emails) != 3 || again.Emails[1].Kind != "home" {
		t.Fatalf("relectura: %+v", again)
	}
}

func TestV4(t *testing.T) {
	c, ct := mustRead(t, v4)
	if ct.Phones[0].Value != "+34600000333" || ct.Phones[0].Kind != "cell" || ct.Birthday != "21/05" || ct.Emails[0].Label != "personal" {
		t.Fatalf("lectura: %+v", ct)
	}
	ed := ct
	ed.Phones = []Entry{{ID: ct.Phones[0].ID, Kind: "work", Value: "+34 600 000 999"}}
	ed.Birthday = "21/05/1990"
	ed.Addresses = []Entry{{Kind: "work", Street: "Avenida Uno 1", Locality: "Sevilla"}}
	if err := apply(c, ct, ed, now); err != nil {
		t.Fatal(err)
	}
	out := c.encode()
	for _, w := range []string{"TEL;VALUE=uri;TYPE=work,voice:tel:+34600000999\r\n", "BDAY:19900521\r\n", "ADR;TYPE=work:;;Avenida Uno 1;Sevilla;;;\r\n"} {
		if !strings.Contains(out, w) {
			t.Errorf("falta %q en\n%s", w, out)
		}
	}
}

func TestNewContact(t *testing.T) {
	c := newCard("u1")
	ed := Contact{Given: "Ana", Family: "Serrano", Emails: []Entry{{Kind: "work", Value: "ana@example.net"}}, Phones: []Entry{{Kind: "cell", Value: "+34 600 000 444"}}}
	if err := apply(c, read("", "/ab/", c), ed, now); err != nil {
		t.Fatal(err)
	}
	out := c.encode()
	for _, w := range []string{"BEGIN:VCARD\r\nVERSION:3.0\r\n", "UID:u1\r\n", "FN:Ana Serrano\r\n", "N:Serrano;Ana;;;\r\n",
		"EMAIL;TYPE=WORK:ana@example.net\r\n", "TEL;TYPE=CELL:+34 600 000 444\r\n", "REV:20261224T100000Z\r\n", "END:VCARD\r\n"} {
		if !strings.Contains(out, w) {
			t.Errorf("falta %q en\n%s", w, out)
		}
	}
	if err := apply(newCard("u2"), Contact{}, Contact{}, now); err == nil {
		t.Error("un contacto vacío no se guarda")
	}
	bad := Contact{Given: "X", Emails: []Entry{{Kind: "home", Value: "sin-arroba"}}}
	if err := apply(newCard("u3"), Contact{}, bad, now); err == nil {
		t.Error("correo sin arroba")
	}
	if err := apply(newCard("u4"), Contact{}, Contact{Given: "X", Birthday: "31/02"}, now); err == nil {
		t.Error("cumpleaños imposible")
	}
}

func TestOldFormatsReadOnly(t *testing.T) {
	_, ct := mustRead(t, "BEGIN:VCARD\r\nVERSION:2.1\r\nN:Uno;Dos\r\nTEL;CELL:600\r\nEND:VCARD\r\n")
	if !ct.ReadOnly || ct.Name != "Dos Uno" || ct.Phones[0].Kind != "cell" {
		t.Fatalf("%+v", ct)
	}
	if _, err := parseCard("BEGIN:VCARD\r\nVERSION:3.0\r\nEND:VCARD\r\nBEGIN:VCARD\r\nVERSION:3.0\r\nEND:VCARD\r\n"); err == nil {
		t.Error("dos contactos en un recurso")
	}
}

func TestFoldLongLines(t *testing.T) {
	c := newCard("u5")
	long := strings.Repeat("ñandú ", 30)
	if err := apply(c, Contact{}, Contact{Given: "X", Note: long}, now); err != nil {
		t.Fatal(err)
	}
	out := c.encode()
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Fatalf("línea de %d octetos", len(l))
		}
	}
	_, again := mustRead(t, out)
	if again.Note != strings.TrimSpace(long) {
		t.Fatalf("nota plegada: %q", again.Note)
	}
}

func TestSortKey(t *testing.T) {
	cs := []Contact{{Name: "Ñu"}, {Name: "nuria"}, {Name: "Álvaro"}, {Name: "beatriz"}, {Name: "Oscar"}}
	Sort(cs)
	got := []string{}
	for _, c := range cs {
		got = append(got, c.Name)
	}
	if strings.Join(got, ",") != "Álvaro,beatriz,nuria,Ñu,Oscar" {
		t.Fatal(got)
	}
}
