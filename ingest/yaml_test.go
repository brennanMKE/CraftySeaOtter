package ingest

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseYAML(t *testing.T) {
	got, err := parseYAML([]byte(`# comment
written_for_release: 1.10   # stays as written
use_when:
- "A: colon"
- goes on over
  two lines
integration:
  minimal_example: |
    if x {
      y()
    }
pitfalls: [yes, "b"]
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"written_for_release": "1.10",
		"use_when":            []any{"A: colon", "goes on over two lines"},
		"integration":         map[string]any{"minimal_example": "if x {\n  y()\n}\n"},
		"pitfalls":            []any{"yes", "b"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func TestParseYAMLRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"empty":         "",
		"only comments": "# a",
		"list":          "- a",
		"scalar":        "a",
		"repeated key":  "a: b\na: c",
		"map in a list": "a:\n  - KEY: purpose",
		"anchor":        "a: &x y",
		"alias":         "a: &x [b]\nc: *x",
		"merge key":     "a: {<<: {b: c}}",
		"tag":           "a: !!str y",
		"null":          "a: null",
		"no value":      "a:",
		"number key":    "1: a",
		"two documents": "a: b\n---\na: c",
		"deep":          "a: " + strings.Repeat("[", 20) + strings.Repeat("]", 20),
		"not UTF-8":     "a: \xff",
		"too large":     strings.Repeat("#", maxFile+1),
	} {
		if got, err := parseYAML([]byte(in)); err == nil {
			t.Errorf("%s: got %#v", name, got)
		}
	}
}

func FuzzParseGuidance(f *testing.F) {
	f.Add("use_when: [b, \"c\"]\nintegration:\n  minimal_example: >\n    i\n")
	f.Fuzz(func(t *testing.T, s string) {
		if g, err := ParseGuidance([]byte(s)); err == nil && g == nil {
			t.Error("no guidance and no error")
		}
	})
}
