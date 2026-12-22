package builtin

import (
	"reflect"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

func TestGoCards(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"api/go1.txt": "pkg fmt, func Print(...interface{})\npkg old/util, func Do()\n" +
			"pkg log/syslog (darwin-amd64), const A = 1\npkg log/syslog (linux-386-cgo), const A = 1\npkg log/syslog (linux-386), const A = 1\n",
		"api/go1.9.txt":  "pkg fmt, func Later()\npkg linked, func F()\npkg gone, func F()\n",
		"api/go1.10.txt": "pkg net/new, type T struct //deprecated #123\npkg linked, func G()\npkg rt/cgo (linux-386-cgo), type I int\npkg x/internal/y, func F()\n",
		"api/next/1.txt": "pkg future, func F() #1\n",
		"api/except.txt": "pkg excepted, func F()\n",

		"src/fmt/doc.go":              "// Package fmt formats [Text] values. It does more.\npackage fmt\n",
		"src/fmt/fmt_test.go":         "// Package fmt is wrong.\npackage fmt\n",
		"src/fmt/gen.go":              "//go:build ignore\n\n// Command gen is wrong.\npackage main\n",
		"src/old/util/util.go":        "// Package util helps.\n//\n// Deprecated: As of Go 1.16, use something else.\npackage util\n",
		"src/log/syslog/doc.go":       "// Package syslog logs.\npackage syslog\n",
		"src/net/new/new_windows.go":  "// Package new is new.\npackage new\n",
		"src/linked/a.go":             "// Package linked reads http://example.com/spec files.\n//\n// Deprecated: it is old.\npackage linked\n",
		"src/rt/cgo/cgo.go":           "// Package cgo is internal support.\npackage cgo\n",
		"src/unsafe/unsafe.go":        "// Package unsafe is unsafe.\npackage unsafe\n",
		"src/x/internal/y/y.go":       "// Package y is internal.\npackage y\n",
		"src/vendor/a.b/c/c.go":       "package c\n",
		"src/cmd/go/main.go":          "package main\n",
		"src/fmt/testdata/p/p.go":     "package p\n",
		"src/excepted/excepted_js.go": "package main\n",
	})
	seed := mustSeed(t, `lang: go
modules:
  other:
    - name: fmt
      keywords: [text]
    - name: old/util
      keywords: [text]
    - name: linked
      keywords: [text]
      summary: "Reads files."
    - name: log/syslog
      keywords: [logging]
    - name: rt/cgo
      keywords: [runtime]
    - name: future
      keywords: [text]
`)
	list, issues, err := GoCards(root, seed)
	if err != nil {
		t.Fatal(err)
	}
	cards := byID(list)
	if len(cards) != 6 {
		t.Errorf("%d cards, want 6", len(cards))
	}
	every := []string{"linux", "macos", "windows"}
	for _, want := range []struct {
		id, summary string
		status      card.Status
		avail       card.Availability
		platforms   []string
	}{
		{"stdlib:go/fmt", "Package fmt formats Text values.", card.StatusActive, card.Availability{Introduced: "1.0"}, every},
		{"stdlib:go/old/util", "Package util helps.", card.StatusDeprecated, card.Availability{Introduced: "1.0", Deprecated: "1.16"}, every},
		{"stdlib:go/linked", "Reads files.", card.StatusDeprecated, card.Availability{Introduced: "1.9"}, every},
		{"stdlib:go/log/syslog", "Package syslog logs.", card.StatusActive, card.Availability{Introduced: "1.0"}, []string{"linux", "macos"}},
		{"stdlib:go/net/new", "Package new is new.", card.StatusActive, card.Availability{Introduced: "1.10"}, every},
		{"stdlib:go/rt/cgo", "Package cgo is internal support.", card.StatusActive, card.Availability{Introduced: "1.10"}, nil},
	} {
		c := cards[want.id]
		if c == nil {
			t.Errorf("no card for %s", want.id)
			continue
		}
		if c.Summary != want.summary || c.Status != want.status || c.Availability["go"] != want.avail || !reflect.DeepEqual(c.Tags.Platform, want.platforms) {
			t.Errorf("%s: got %q %s %+v %v", want.id, c.Summary, c.Status, c.Availability["go"], c.Tags.Platform)
		}
	}
	for _, want := range []struct {
		kind IssueKind
		id   string
	}{
		{Refused, "stdlib:go/future"}, {Mismatch, "stdlib:go/gone"},
		{Unseeded, "stdlib:go/net/new"}, {Unindexed, "stdlib:go/unsafe"},
	} {
		if !hasIssue(issues, want.kind, want.id, "") {
			t.Errorf("no %s issue for %s in %v", want.kind, want.id, issues)
		}
	}
	if len(issues) != 4 {
		t.Errorf("issues: %v", issues)
	}
	if _, more, err := Write(t.TempDir(), list, day1); err != nil || len(more) > 0 {
		t.Error(err, more)
	}
}
