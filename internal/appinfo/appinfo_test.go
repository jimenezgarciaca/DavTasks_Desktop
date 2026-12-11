package appinfo

import (
	"os"
	"strings"
	"testing"
)

func TestIsRelease(t *testing.T) {
	for v, want := range map[string]bool{
		"0.1.0":  true,
		"1.10.3": true,
		"dev":    false,
		"1.0":    false,
		"01.0.0": false,
		"1.0.0-": false,
	} {
		if got := IsRelease(v); got != want {
			t.Errorf("IsRelease(%q) = %v, quiero %v", v, got, want)
		}
	}
}

func TestDisplay(t *testing.T) {
	Version, Commit = "0.1.0", "0123456789abcdef"
	t.Cleanup(func() { Version, Commit = "dev", "" })
	if got := Display(); got != "DavTasks Desktop 0.1.0 (0123456)" {
		t.Errorf("Display() = %q", got)
	}
}

// El fichero VERSION debe tener una versión semántica y su entrada en el CHANGELOG.
func TestVersionFileAndChangelog(t *testing.T) {
	raw, err := os.ReadFile("../../VERSION")
	if err != nil {
		t.Fatal(err)
	}
	v := strings.TrimSpace(string(raw))
	if !IsRelease(v) {
		t.Fatalf("VERSION %q no es una versión semántica", v)
	}
	changelog, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(changelog), "## "+v) {
		t.Fatalf("CHANGELOG.md no tiene la sección \"## %s\"", v)
	}
}
