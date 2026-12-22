package ingest

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseYAML(t *testing.T) {
	got, err := parseYAML([]byte("\ufeff---\r\n" + `# comment
written_for_release: v1.2.0   # trailing
use_when:
- "A: colon, a \"quote\" and # no comment"   # comment
-   'It''s single'
avoid_when: [one, "two, three", four]  # c
alternatives: []
empty:
integration:
    config:
      - 'KEY: purpose'
    minimal_example: |
      if x {

        y()  # kept
      }

pitfalls:
  - >-
    folded
    text

    next
  - https://github.com/acme/widget#readme
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"written_for_release": "v1.2.0",
		"use_when":            []any{`A: colon, a "quote" and # no comment`, "It's single"},
		"avoid_when":          []any{"one", "two, three", "four"},
		"alternatives":        []any{},
		"integration": map[string]any{
			"config":          []any{"KEY: purpose"},
			"minimal_example": "if x {\n\n  y()  # kept\n}\n",
		},
		"pitfalls": []any{"folded text\nnext", "https://github.com/acme/widget#readme"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func TestParseYAMLRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"repeated key":     "a: 1\na: 2",
		"map in a list":    "a:\n  - KEY: purpose",
		"anchor":           "a: &x y",
		"alias":            "a: *x",
		"tag":              "a: !!str y",
		"flow map":         "a: {b: c}",
		"nested flow list": "a: [[b]]",
		"open list":        "a: [b,\n  c]",
		"open quote":       "a: \"b\n  c\"",
		"after a quote":    `a: "b" c`,
		"plain lines":      "a: b\n  c",
		"null":             "a: null",
		"tab":              "a:\n\t- b",
		"wrong indent":     "a:\n    - b\n  - c",
		"two documents":    "a: b\n---\na: c",
		"top-level list":   "- a",
		"block indicator":  "a: |2\n  b",
		"deep":             "a:\n b:\n  c:\n   d:\n    e:\n     f:\n      g: h",
		"not UTF-8":        "a: \xff",
		"too large":        strings.Repeat(" ", maxFile+1),
	} {
		if got, err := parseYAML([]byte(in)); err == nil {
			t.Errorf("%s: got %#v", name, got)
		}
	}
}

func FuzzParseYAML(f *testing.F) {
	f.Add("a: [b, \"c\"]\nd:\n  - 'e'\n  - |-\n    f\ng:\n  h: >\n    i\n")
	f.Fuzz(func(t *testing.T, s string) {
		parseYAML([]byte(s)) // must return
	})
}
