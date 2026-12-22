package index_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

func replace(t *testing.T, dir, ds, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dataset.Path(dir, ds), name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBrokenVocabularyFiles(t *testing.T) {
	for name, tc := range map[string]struct{ file, text, reason string }{
		"syntax":     {"keywords.yaml", "keywords: {", "it can't be parsed as YAML; its keywords are left out"},
		"alias":      {"keywords.yaml", "keywords: *PLANTED", "it can't be parsed as YAML"}, // the parser's error quotes the name
		"no list":    {"modules.yaml", "modules: PLANTED", "it has no list of modules; its modules are left out"},
		"no fields":  {"modules.yaml", "modules:\n  - PLANTED", "line 2 is not an entry with named fields"},
		"too large":  {"blueprints.yaml", "#" + strings.Repeat("x", 1<<20), "it is larger than 1048576 bytes; its blueprints are left out"},
		"not a file": {"keywords.yaml", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			indextest.Write(t, dir, "a", indextest.Dataset{Cards: []*card.Card{indextest.Package("a/one", "s", "oidc")}})
			indextest.Write(t, dir, "b", indextest.Dataset{Cards: []*card.Card{indextest.Package("b/two", "s", "oidc")}, NoVocab: true})
			replace(t, dir, "a", tc.file, tc.text)
			r := build(t, dir)
			if tc.reason == "" { // an empty file has no entries
				if len(r.Refused) != 0 || r.Keywords != 0 {
					t.Errorf("%+v", r)
				}
				return
			}
			if len(r.Refused) != 1 || r.Refused[0].File != tc.file || r.Refused[0].Dataset != "a" || !strings.HasPrefix(r.Refused[0].Reason, tc.reason) || strings.Contains(r.Refused[0].Reason, "PLANTED") {
				t.Errorf("%+v", r.Refused)
			}
			if got := []bool{r.Keywords > 0, r.Modules > 0, r.Blueprints > 0}; !slices.Equal(got, []bool{tc.file != "keywords.yaml", tc.file != "modules.yaml", tc.file != "blueprints.yaml"}) {
				t.Errorf("the other files count: %v", got)
			}
			db := open(t, dir)
			expect(t, find(t, db, index.Query{}), "a/one", "b/two")

			// Another dataset with the same vocabulary makes up for it.
			indextest.Write(t, dir, "c", indextest.Dataset{})
			if r := build(t, dir); len(r.Refused) != 1 || r.Keywords != 12 || r.Modules != 5 || r.Blueprints == 0 {
				t.Errorf("with a good copy: %+v", r)
			}
		})
	}
}

// While the public vocabulary can't be read, nothing says what a company may not
// redefine.
func TestBrokenPublicVocabularyLetsNobodyRedefineIt(t *testing.T) {
	dir := t.TempDir()
	indextest.Write(t, dir, "d", indextest.Dataset{})
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{NoVocab: true})
	replace(t, dir, "acme/platform", "keywords.yaml", "- { keyword: auth, meaning: Planted }\n- { keyword: badge }\n")
	replace(t, dir, "acme/platform", "modules.yaml", "- { module: badges }\n")
	replace(t, dir, "d", "keywords.yaml", "{")
	r := build(t, dir)
	if r.Keywords != 0 || r.Modules != 6 || len(r.Refused) != 1 || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "the keywords of dataset acme/platform were ignored") {
		t.Errorf("%+v", r)
	}
	indextest.Write(t, dir, "e", indextest.Dataset{}) // a good public copy
	if r := build(t, dir); r.Keywords != 13 || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "defines keyword auth differently") {
		t.Errorf("%+v", r)
	}
	// A company's own broken file costs only its own names.
	indextest.Write(t, dir, "d", indextest.Dataset{})
	replace(t, dir, "acme/platform", "keywords.yaml", "{")
	if r := build(t, dir); r.Keywords != 12 || r.Modules != 6 || len(r.Refused) != 1 || r.Refused[0].Dataset != "acme/platform" {
		t.Errorf("%+v", r)
	}
}

func TestLongSignalsLineStopsNothingElse(t *testing.T) {
	dir := t.TempDir()
	indextest.Write(t, dir, "a", indextest.Dataset{Cards: []*card.Card{indextest.Package("a/one", "s")},
		Signals: []string{`{"package_id":"a/one","x":"` + strings.Repeat("x", 1<<20) + `"}`}})
	indextest.Write(t, dir, "b", indextest.Dataset{Cards: []*card.Card{indextest.Package("b/two", "s")}})
	if r := build(t, dir); len(r.Refused) != 1 || r.Refused[0].File != "signals.jsonl" || r.Cards != 2 {
		t.Errorf("%+v", r)
	}
}
