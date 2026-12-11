package recur

import (
	"os"
	"strings"
	"testing"
	"time"
)

// La misma tabla que ejecuta DavTasks contra RepeatTaskHelper.computeNextDueDate.
func TestSharedVectors(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/repeat-vectors.tsv")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		n++
		cols := strings.Split(line, "\t")
		if len(cols) != 5 {
			t.Fatalf("formato incorrecto: %q", line)
		}
		ruleText, from, dueText, completedText, want := cols[0], cols[1], cols[2], cols[3], cols[4]
		rule, err := Parse(ruleText, loc)
		if err != nil {
			t.Errorf("%s: %v", line, err)
			continue
		}
		due := parseDue(t, dueText, loc)
		var completed time.Time
		if completedText != "-" {
			completed = parseDue(t, completedText, loc).T
		}
		now := time.Date(2026, 12, 11, 10, 0, 0, 0, loc)
		next, ok := Next(rule, due, completed, from == "COMPLETION", now)
		got := "END"
		if ok {
			got = format(next)
		}
		if got != want {
			t.Errorf("%s\n    obtenido: %s", line, got)
		}
	}
	if n < 20 {
		t.Fatalf("tabla incompleta: %d casos", n)
	}
}

func parseDue(t *testing.T, s string, loc *time.Location) Due {
	t.Helper()
	if strings.Contains(s, "T") {
		v, err := time.ParseInLocation("2006-01-02T15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return Due{T: v, HasTime: true}
	}
	v, err := time.ParseInLocation("2006-01-02", s, loc)
	if err != nil {
		t.Fatal(err)
	}
	return Due{T: v}
}

func format(d Due) string {
	if d.HasTime {
		return d.T.Format("2006-01-02T15:04")
	}
	return d.T.Format("2006-01-02")
}

func TestCountAndInvalid(t *testing.T) {
	r, err := Parse("RRULE:FREQ=DAILY;COUNT=4", time.UTC)
	if err != nil || r.Count() != 4 {
		t.Fatalf("COUNT = %v, %v", r, err)
	}
	if _, err := Parse("FREQ=NUNCA", time.UTC); err == nil {
		t.Fatal("una regla inválida debe dar error")
	}
}
