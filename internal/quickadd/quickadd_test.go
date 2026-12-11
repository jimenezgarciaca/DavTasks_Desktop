package quickadd

import (
	"reflect"
	"testing"
	"time"
)

// Jueves 10 de diciembre de 2026, 16:00.
var now = time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)

func TestParse(t *testing.T) {
	p := func(n int) *int { return &n }
	cases := []struct {
		in   string
		want Result
	}{
		{"Llamar a Ana @mañana @17:30 #trabajo !!", Result{Title: "Llamar a Ana", Tags: []string{"trabajo"}, Date: "2026-12-11", Time: "17:30", Priority: p(PriorityMedium)}},
		{"Pagar alquiler @1/12 *mensual +Casa", Result{Title: "Pagar alquiler", Tags: []string{}, List: "Casa", Date: "2027-12-01", RRule: "FREQ=MONTHLY"}},
		{"Revisar #(dos palabras) +(Lista larga) !!!", Result{Title: "Revisar", Tags: []string{"dos palabras"}, List: "Lista larga", Priority: p(PriorityHigh)}},
		{"Nota \\#1 para @pepe", Result{Title: "Nota #1 para @pepe", Tags: []string{}}},
		{"Llamar @15:00", Result{Title: "Llamar", Tags: []string{}, Date: "2026-12-11", Time: "15:00"}},
		{"Llamar @17h", Result{Title: "Llamar", Tags: []string{}, Date: "2026-12-10", Time: "17:00"}},
		{"Gimnasio *lunes,jueves", Result{Title: "Gimnasio", Tags: []string{}, Date: "2026-12-10", RRule: "FREQ=WEEKLY;BYDAY=MO,TH"}},
		{"Riego *3d @lunes !baja", Result{Title: "Riego", Tags: []string{}, Date: "2026-12-14", RRule: "FREQ=DAILY;INTERVAL=3", Priority: p(PriorityLow)}},
		{"Informe *laborables @2026-12-20 #a #A", Result{Title: "Informe", Tags: []string{"a"}, Date: "2026-12-20", RRule: "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"}},
		{"Viaje @finde @2s", Result{Title: "Viaje", Tags: []string{}, Date: "2026-12-24"}},
		{"Fecha mala @31/2", Result{Title: "Fecha mala @31/2", Tags: []string{}}},
		{"Domingos *domingo", Result{Title: "Domingos", Tags: []string{}, Date: "2026-12-10", RRule: "FREQ=WEEKLY;BYDAY=SU"}},
	}
	for _, c := range cases {
		got := Parse(c.in, now)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q\n  obtenido %+v\n  quiero   %+v", c.in, got, c.want)
		}
	}
}

func TestSplitLines(t *testing.T) {
	got := SplitLines("- uno\n\n• dos\n3. tres\n[ ] cuatro\n- [x] cinco\n*semanal seis\n* siete\n")
	want := []string{"uno", "dos", "tres", "cuatro", "cinco", "*semanal seis", "siete"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
}
