package tasks

import (
	"reflect"
	"testing"
)

func TestFoldTag(t *testing.T) {
	for in, want := range map[string]string{"PITÁGORAS": "pitagoras", " Pitágoras ": "pitagoras", "Año": "ano", "ÜBER": "uber"} {
		if got := FoldTag(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestCanonicalTags(t *testing.T) {
	known := []TagCount{{Name: "PITÁGORAS", Count: 3}, {Name: "casa", Count: 1}}
	got := CanonicalTags([]string{"pitagoras", "Casa", "nueva", "PITAGORAS", " "}, known)
	want := []string{"PITÁGORAS", "casa", "nueva"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}
