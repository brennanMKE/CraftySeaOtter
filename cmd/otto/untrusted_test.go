package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

// Tags of cards are not checked on the client, and a note is otto's own words.
func TestNotesDoNotQuoteCards(t *testing.T) {
	c := newCLI(t)
	p := indextest.Package("a/b", "s")
	p.Tags.Lang = []string{"go", planted}
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: []*card.Card{p}})
	c.ok("index")
	_, errOut, _ := c.run("find", "--lang", "cobol")
	contains(t, errOut, "cards have: go")
	if strings.Contains(errOut, "PLANTED") {
		t.Errorf("a card's tag is in a note: %s", errOut)
	}
}

// The project's files are untrusted too: an agent may run otto in a repo it has
// just cloned.
func TestPlanTextStaysInBlocks(t *testing.T) {
	c := fixture(t)
	file := filepath.Join(c.dir, ".otto", "modules.yaml")
	check := func(args ...string) {
		t.Helper()
		out, errOut, _ := c.run(args...)
		fence := ""
		for l := range strings.Lines(out + errOut) {
			l = strings.TrimSuffix(l, "\n")
			switch {
			case fence == "" && strings.HasPrefix(l, "```"):
				fence = strings.TrimSuffix(l, "text")
			case fence != "" && l == fence:
				fence = ""
			case fence == "" && strings.Contains(l, "PLANTED"):
				t.Errorf("%v: %q", args, l)
			}
		}
	}
	write(t, file, strings.ReplaceAll(`blueprint: X
lang: [X]
targets: { macos: 14.X, X: 1 }
modules:
  - { module: X, stage: X, choice: X, reason: X, status: X, depends_on: [Xx], interface: X }
  - { module: auth, stage: systems, choice: net/client, reason: X, interface: x }
`, "X", planted))
	for _, args := range [][]string{{"plan"}, {"plan", "check"}, {"find", "--module", "auth"}} {
		check(args...)
	}
	write(t, file, "targets: { "+planted+": 1, "+planted+": 2 }\n")
	for _, args := range [][]string{{"plan"}, {"plan", "check"}, {"find"}} {
		check(args...)
	}
	if _, errOut, code := c.run("plan"); code != 1 || !strings.Contains(errOut, "is not a valid plan; see line 1") {
		t.Errorf("a broken plan: exit %d, %s", code, errOut)
	}
}

func TestPlanNewStaysInTheProject(t *testing.T) {
	c, other := fixture(t), t.TempDir()
	if err := os.Symlink(other, filepath.Join(c.dir, ".otto")); err != nil {
		t.Skip(err)
	}
	_, errOut, code := c.run("plan", "new", "--blueprint", "web-app")
	if _, err := os.Stat(filepath.Join(other, "modules.yaml")); err == nil || code != 1 {
		t.Errorf("plan new wrote outside the project: exit %d, %s", code, errOut)
	}
}
