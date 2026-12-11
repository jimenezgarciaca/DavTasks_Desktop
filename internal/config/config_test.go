package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSaveLoadDelete(t *testing.T) {
	s := &Store{Dir: filepath.Join(t.TempDir(), "conf")}
	c, err := s.Load()
	if err != nil || c != (Config{}) {
		t.Fatalf("Load sin fichero = %+v, %v", c, err)
	}
	want := Config{ServerURL: "https://example.com/dav/", Username: "usuario"}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || got != want {
		t.Fatalf("Load = %+v, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(s.path())
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("permisos %v, quiero 0600", fi.Mode().Perm())
		}
	}
	raw, _ := os.ReadFile(s.path())
	for _, word := range []string{"password", "contraseña"} {
		if contains(string(raw), word) {
			t.Fatalf("el fichero de configuración menciona %q", word)
		}
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal("borrar dos veces debe funcionar:", err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
