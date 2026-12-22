package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

// The steps of issue 0028: a package that one dataset withdrew must go, although
// another dataset's vocabulary is broken.
func TestBrokenVocabularyDoesNotStopSync(t *testing.T) {
	p, c := newPublisher(t), newCLI(t)
	keep, gone := indextest.Package("a/keep", "s", "oidc"), indextest.Package("a/gone", "s", "oidc")
	p.base("first", indextest.Package("b/one", "s", "oidc"))
	p.base("second", keep, gone)
	c.ok("init", "--source", p.dir, "--key", p.keyFile())
	c.ok("add", "first")
	c.ok("add", "second")
	c.sync(0)
	write(t, filepath.Join(dataset.Path(c.home, "first"), "keywords.yaml"), "keywords: {")
	p.delta("second", keep)
	out, _, code := c.run("sync")
	if code != 4 {
		t.Errorf("sync: exit %d", code)
	}
	contains(t, out, "second: updated", "Refused: keywords.yaml in first: it can't be parsed as YAML; its keywords are left out, so filters and lists may miss some")
	if got := c.find("--keyword", "auth"); !slices.Equal(got, []string{"a/keep", "b/one"}) { // with the other dataset's copy
		t.Errorf("find: %v", got)
	}
	if _, _, code := c.run("show", "a/gone"); code != 3 {
		t.Errorf("the withdrawn package is still there: exit %d", code)
	}
	out, _, code = c.run("index", "--json")
	contains(t, out, `"file":"keywords.yaml"`)
	if code != 4 {
		t.Errorf("index: exit %d", code)
	}
}
