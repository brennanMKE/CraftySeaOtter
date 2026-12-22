package ingest

import (
	"strings"
	"testing"
)

// A description may hold characters that show as nothing and that a card
// refuses. They should be dropped, not make the package impossible to add.
func TestInvisibleDescription(t *testing.T) {
	for _, r := range []rune{0x034F, 0x115F, 0x3164, 0xE0080} {
		f := newFake()
		f.setRepo("acme", "widget", "R_1", obj{"description": "Makes" + string(r) + " widgets."})
		f.releases(rel("v1.0.0", "2026-12-01T00:00:00Z"))
		f.tag("v1.0.0", 1, nil)
		if res, err := f.builder(t).Build(t.Context(), "acme", "widget"); err != nil {
			t.Errorf("%U: %v", r, err)
		} else if strings.ContainsRune(res.Card.Summary, r) {
			t.Errorf("%U is in the summary", r)
		}
	}
}

// "go get" reads these hosts' paths as repos, as it does github.com's, so the
// module is another repo's.
func TestModuleOnAnotherForge(t *testing.T) {
	for _, module := range []string{"gitlab.com/other/thing", "bitbucket.org/other/thing"} {
		f := newFake()
		f.releases(rel("v1.0.0", "2026-12-01T00:00:00Z"))
		f.tag("v1.0.0", 1, goFiles(module))
		if in := mustBuild(t, f.builder(t)).Card.Install; len(in) != 0 {
			t.Errorf("%s: got %v", module, in)
		}
	}
}
