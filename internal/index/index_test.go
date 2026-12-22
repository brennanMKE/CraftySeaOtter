package index_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

var now = time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

// options takes the sources from the config that indextest.Write made.
func options(t testing.TB, home string) index.Options {
	t.Helper()
	return index.Options{Now: now, Sources: indextest.Config(t, home).InstalledSource}
}

func build(t testing.TB, home string) *index.Report {
	t.Helper()
	r, err := index.Build(context.Background(), home, options(t, home))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func open(t testing.TB, home string) *index.DB {
	t.Helper()
	db, err := index.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func find(t testing.TB, db *index.DB, q index.Query) []string {
	t.Helper()
	if q.Limit == 0 {
		q.Limit = 100
	}
	rows, err := db.Find(q)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, r := range rows.Rows {
		ids = append(ids, r.PackageID)
	}
	return ids
}

func expect(t testing.TB, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestActivity(t *testing.T) {
	home := t.TempDir()
	sig := indextest.Signal
	old := func(id, date string) *card.Card {
		c := indextest.Package(id, "x", "logging")
		c.Release.Date = date + "T00:00:00Z"
		return c
	}
	indextest.Write(t, home, "d", indextest.Dataset{
		Cards: []*card.Card{
			old("a/release", "2026-07-01"), old("a/commits", "2020-01-01"), old("a/quiet-release", "2025-07-01"),
			old("a/quiet-commit", "2020-01-01"), old("a/quiet-push", "2020-01-01"), old("a/stale", "2025-06-01"),
			old("a/used", "2023-12-20"), old("a/starred", "2023-12-20"), old("a/less-used", "2023-12-20"), old("a/used-old", "2023-12-19"),
			old("a/archived", "2026-12-01"), old("a/no-signals-new", "2026-12-01"), old("a/no-signals-old", "2020-01-01"),
		},
		Signals: []string{
			sig("a/release", 1, 1, 0, "2026-07-01", "2020-01-01", false),
			sig("a/commits", 1, 1, 10, "2020-01-01", "2026-12-01", false),
			sig("a/quiet-release", 1, 1, 0, "2025-07-01", "2020-01-01", false),
			sig("a/quiet-commit", 1, 1, 9, "2020-01-01", "2020-01-01", false),
			sig("a/quiet-push", 1, 1, 0, "2020-01-01", "2026-01-01", false),
			sig("a/stale", 1, 1, 0, "2025-06-01", "2025-06-01", false),
			sig("a/used", 1, 1000, 0, "2023-12-20", "2023-12-20", false),
			sig("a/starred", 10000, 1, 0, "2023-12-20", "2023-12-20", false),
			sig("a/less-used", 9999, 999, 0, "2023-12-20", "2023-12-20", false),
			sig("a/used-old", 10000, 1000, 0, "2023-12-19", "2023-12-19", false),
			sig("a/archived", 1, 1, 50, "2026-12-01", "2026-12-01", true),
		},
	})
	build(t, home)
	db := open(t, home)
	for id, want := range map[string]string{
		"a/release": "active", "a/commits": "active", "a/quiet-release": "quiet", "a/quiet-commit": "quiet", "a/quiet-push": "quiet",
		"a/used": "quiet", "a/starred": "quiet", "a/less-used": "stale", "a/used-old": "stale",
		"a/stale": "stale", "a/archived": "archived", "a/no-signals-new": "active", "a/no-signals-old": "unknown",
	} {
		if r, err := db.Get(id); err != nil || r == nil || r.Activity != want {
			t.Errorf("%s: got %+v, %v; want %s", id, r, err, want)
		}
	}
}

func TestOrder(t *testing.T) {
	home := t.TempDir()
	pkg, sig := indextest.Package, indextest.Signal
	quiet := pkg("b/quiet", "s", "auth")
	quiet.Release.Date = "2025-10-01T00:00:00Z"
	indextest.Write(t, home, "d", indextest.Dataset{
		Cards: []*card.Card{
			quiet, pkg("b/two", "s", "oidc", "passkeys"), pkg("b/popular", "s", "oidc"), pkg("b/starred", "s", "oidc"),
			pkg("b/plain-b", "s", "oidc"), pkg("b/plain-a", "s", "oidc"), pkg("b/unrated", "s", "oidc"),
		},
		Signals: []string{
			sig("b/quiet", 9999, 9999, 0, "2025-10-01", "2025-10-01", false),
			sig("b/two", 0, 0, 20, "2026-12-01", "2026-12-01", false),
			sig("b/popular", 1, 50, 20, "2026-12-01", "2026-12-01", false),
			sig("b/starred", 900, 10, 20, "2026-12-01", "2026-12-01", false),
			sig("b/plain-a", 5, 10, 20, "2026-12-01", "2026-12-01", false),
			sig("b/plain-b", 5, 10, 20, "2026-12-01", "2026-12-01", false),
		},
	})
	build(t, home)
	db := open(t, home)
	// Keyword count, then activity, dependents, stars, id. Unknown numbers are last.
	expect(t, find(t, db, index.Query{Keywords: []string{"oidc", "passkeys", "auth"}, AnyKeyword: true}),
		"b/two", "b/popular", "b/starred", "b/plain-a", "b/plain-b", "b/unrated", "b/quiet")
	// Nothing asked for: activity decides first.
	expect(t, find(t, db, index.Query{}), "b/popular", "b/starred", "b/plain-a", "b/plain-b", "b/two", "b/unrated", "b/quiet")
	expect(t, find(t, db, index.Query{Limit: 2}), "b/popular", "b/starred")
}

func TestTextOutranksPopularity(t *testing.T) {
	home := t.TempDir()
	pkg, sig := indextest.Package, indextest.Signal
	indextest.Write(t, home, "d", indextest.Dataset{
		Cards: []*card.Card{
			pkg("c/portiko", "Passkey (WebAuthn) sign-in with an OIDC provider for Go web apps.", "auth", "passkeys", "oidc"),
			pkg("c/router", "Request router for Go web apps.", "networking"),
			pkg("c/logs", "Structured logs.", "logging"),
		},
		Signals: []string{sig("c/router", 9000, 9000, 90, "2026-12-01", "2026-12-01", false)},
	})
	build(t, home)
	db := open(t, home)
	q := index.Query{Words: []string{"passkey auth for a Go web app"}}
	expect(t, find(t, db, q), "c/portiko", "c/router")
	expect(t, find(t, db, index.Query{Words: []string{"login"}}), "c/portiko")                  // through the synonym
	expect(t, find(t, db, index.Query{Words: []string{"the", "for"}}), "c/router", "c/portiko") // only common words, so they count
	for _, words := range []string{`"`, `" OR name:*`, "NEAR(a b)", "summary : x", "***", "-", "a\"b", "AND OR NOT", "^x + y"} {
		find(t, db, index.Query{Words: []string{words}}) // must not be a syntax error
	}
}

func TestGroupsAndLimit(t *testing.T) {
	home := t.TempDir()
	var cards []*card.Card
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		cards = append(cards, indextest.Platform("platform:apple/"+n, "s", "10.15", "auth"))
		inc := indextest.Package("inc/"+n, "s", "auth", "oidc", "passkeys")
		inc.Stage = card.StageIncubating
		cards = append(cards, inc)
	}
	cards = append(cards, indextest.Package("pub/one", "s", "auth"), indextest.Package("pub/two", "s", "auth"))
	indextest.Write(t, home, "d", indextest.Dataset{Cards: cards})
	company := indextest.Package("acme:git.acme.internal/platform/auth", "s", "auth")
	other := indextest.Package("beta:git.beta.internal/platform/auth", "s", "auth")
	indextest.Write(t, home, "acme/platform", indextest.Dataset{Cards: []*card.Card{company}, NoVocab: true})
	indextest.Write(t, home, "beta/tools", indextest.Dataset{Cards: []*card.Card{other}, NoVocab: true})
	if r := build(t, home); r.Datasets != 3 || r.Cards != 16 || len(r.Refused)+len(r.Warnings) > 0 {
		t.Errorf("report: %+v", r)
	}
	db := open(t, home)
	builtins := []string{"platform:apple/a", "platform:apple/b", "platform:apple/c", "platform:apple/d", "platform:apple/e"}
	acme, beta := company.PackageID, other.PackageID

	expect(t, find(t, db, index.Query{Keywords: []string{"auth"}}),
		slices.Concat([]string{acme, beta}, builtins, []string{"pub/one", "pub/two", "inc/a", "inc/b", "inc/c"})...)
	expect(t, find(t, db, index.Query{BuiltinsFirst: true, Limit: 7}), slices.Concat(builtins[:4], []string{acme, beta, "pub/one"})...)
	expect(t, find(t, db, index.Query{Priority: func(c string) int { return map[string]int{"acme": 1, "beta": 5}[c] }, Limit: 3}), beta, acme, builtins[0])
	// A company below the public priority comes after built-ins and public packages.
	expect(t, find(t, db, index.Query{Priority: func(string) int { return -1 }, Limit: 9}),
		slices.Concat(builtins, []string{"pub/one", "pub/two", acme, beta})...)
	expect(t, find(t, db, index.Query{Builtin: index.BuiltinOnly}), append(slices.Clone(builtins), "platform:apple/f")...)
	expect(t, find(t, db, index.Query{Builtin: index.BuiltinExclude}), acme, beta, "pub/one", "pub/two", "inc/a", "inc/b", "inc/c")
}

func TestCorruptedCards(t *testing.T) {
	home := t.TempDir()
	pkg := indextest.Package
	h := indextest.Write(t, home, "d", indextest.Dataset{Cards: []*card.Card{
		pkg("d/good", "s"), pkg("d/changed", "s"), pkg("d/missing", "s"), pkg("d/unknown-status", "s"), pkg("d/swapped", "s"),
	}})
	path := func(id string) string { return filepath.Join(home, "cards", h[id]+".json") }
	data, err := os.ReadFile(path("d/changed"))
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(path("d/changed"), []byte(strings.Replace(string(data), "MIT", "GPL", 1)), 0o644))
	must(os.Remove(path("d/missing")))
	list := filepath.Join(home, "datasets", "d", "index.jsonl")
	lines, err := os.ReadFile(list)
	must(err)
	text := strings.Replace(string(lines), h["d/swapped"], h["d/good"], 1)
	text = strings.Replace(text, `"package_id":"d/unknown-status","status":"active"`, `"package_id":"d/unknown-status","status":"paused"`, 1)
	text += "{not json\n" + `{"package_id":"../../etc","card_hash":"../../../etc/passwd"}` + "\n"
	must(os.WriteFile(list, []byte(text), 0o644))

	r := build(t, home)
	var reasons []string
	for _, x := range r.Refused {
		reasons = append(reasons, x.PackageID+": "+x.Reason)
	}
	expect(t, reasons, "d/changed: the card's bytes do not match its hash", "d/missing: the card file is missing",
		"d/unknown-status: the line has an unknown status", "d/swapped: the card is for another package",
		": the line is not valid JSON", ": the card hash is not a SHA-256")
	db := open(t, home)
	expect(t, find(t, db, index.Query{}), "d/good")

	// A card that changes after the index was built is caught when it is read.
	row, err := db.Get("d/good")
	must(err)
	must(os.WriteFile(path("d/good"), []byte("{}"), 0o644))
	if _, err := db.Card(row); err == nil {
		t.Error("read a card whose bytes don't match its hash")
	}
}

func TestSameCardInTwoDatasets(t *testing.T) {
	home := t.TempDir()
	older, newer := indextest.Package("e/pkg", "old"), indextest.Package("e/pkg", "new")
	older.Release.Date = "2026-01-01T00:00:00Z"
	same := indextest.Package("e/held", "s")
	held := indextest.Package("e/held", "s")
	held.Status = card.StatusSuspended
	indextest.Write(t, home, "a", indextest.Dataset{Cards: []*card.Card{newer, held}})
	indextest.Write(t, home, "b", indextest.Dataset{Cards: []*card.Card{older, same}})
	build(t, home)
	db := open(t, home)
	for id, want := range map[string]string{"e/pkg": "new active", "e/held": "s suspended"} {
		if r, err := db.Get(id); err != nil || r.Summary+" "+r.Status != want {
			t.Errorf("%s: %+v, %v; want %s", id, r, err, want)
		}
	}
}

func TestForkReplacesUpstream(t *testing.T) {
	home := t.TempDir()
	up := indextest.Package("f/portiko", "Passkey sign-in", "passkeys")
	up.Guidance = &card.Guidance{UseWhen: []string{"x"}, Source: card.SourceRepo}
	fork := indextest.Package("acme:git.acme.internal/forks/portiko", "")
	fork.Upstream, fork.Tags = "f/portiko", nil
	sneaky := indextest.Package("g/fake", "s", "passkeys") // a public card can't replace another
	sneaky.Upstream = "f/portiko"
	indextest.Write(t, home, "d", indextest.Dataset{Cards: []*card.Card{up, sneaky}})
	indextest.Write(t, home, "acme/platform", indextest.Dataset{Cards: []*card.Card{fork}, NoVocab: true})
	build(t, home)
	db := open(t, home)
	expect(t, find(t, db, index.Query{Keywords: []string{"passkeys"}, Lang: []string{"go"}}), fork.PackageID, "g/fake")
	if r, err := db.Get(fork.PackageID); err != nil || r.Summary != "Passkey sign-in" || r.Guidance != "repo" {
		t.Errorf("fork inherits: %+v, %v", r, err)
	}
	if r, err := db.Get("f/portiko"); err != nil || r.ReplacedBy != fork.PackageID {
		t.Errorf("upstream: %+v, %v", r, err)
	}
}

func TestFailedBuildKeepsTheOldIndex(t *testing.T) {
	home := t.TempDir()
	if _, err := index.Open(home); !errors.Is(err, index.ErrNoIndex) {
		t.Errorf("no index: got %v", err)
	}
	indextest.Write(t, home, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("a/one", "s")}})
	build(t, home)
	indextest.Write(t, home, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("a/two", "s")}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := index.Build(ctx, home, options(t, home)); err == nil {
		t.Error("a cancelled build made an index")
	}
	expect(t, find(t, open(t, home), index.Query{}), "a/one")
	if left, _ := filepath.Glob(filepath.Join(home, "*.tmp*")); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestRebuildDuringLookups(t *testing.T) {
	home := t.TempDir()
	one := []*card.Card{indextest.Package("a/one", "s"), indextest.Package("a/two", "s")}
	indextest.Write(t, home, "d", indextest.Dataset{Cards: one})
	build(t, home)
	held := open(t, home) // open before the replacement, used after it

	opts := options(t, home)
	done := make(chan error, 1)
	go func() {
		for range 10 {
			if _, err := index.Build(context.Background(), home, opts); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for running := true; running; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			running = false
		default:
			db, err := index.Open(home)
			if err != nil {
				t.Fatal(err)
			}
			expect(t, find(t, db, index.Query{}), "a/one", "a/two")
			db.Close()
		}
	}

	indextest.Write(t, home, "d", indextest.Dataset{Cards: one[:1]})
	build(t, home)
	expect(t, find(t, held, index.Query{}), "a/one", "a/two")
	expect(t, find(t, open(t, home), index.Query{}), "a/one")
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"14", "14.0", 0}, {"10.15", "10.9", 1}, {"v1.2.0", "1.2", 0}, {"v1.4.2-acme.3", "v1.4.2", -1},
		{"1.0-rc.2", "1.0-rc.10", -1}, {"10.0.17763", "10.0.9", 1}, {"1.0+b1", "1.0", 0},
	} {
		got := index.CompareVersions(c.a, c.b)
		if got = max(-1, min(1, got)); got != c.want {
			t.Errorf("CompareVersions(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func BenchmarkBuild10k(b *testing.B) {
	home := b.TempDir()
	indextest.Write(b, home, "d", indextest.Generate(10000))
	for b.Loop() {
		build(b, home)
	}
}

func TestRefusedCardWarnsAboutAnOlderCopy(t *testing.T) {
	home := t.TempDir()
	old, cur, held := indextest.Package("e/pkg", "old"), indextest.Package("e/pkg", "new"), indextest.Package("e/held", "s")
	old.Release.Date, old.Release.Tag = "2026-01-01T00:00:00Z", "v1.0.0"
	yanked := indextest.Package("e/held", "s")
	yanked.Status = card.StatusYanked
	h := indextest.Write(t, home, "a", indextest.Dataset{Cards: []*card.Card{cur, yanked}})
	indextest.Write(t, home, "b", indextest.Dataset{Cards: []*card.Card{old, held}})
	for _, hash := range h {
		if err := os.WriteFile(filepath.Join(home, "cards", hash+".json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := build(t, home)
	if len(r.Refused) != 2 || len(r.Warnings) != 2 || !strings.Contains(r.Warnings[1], "e/pkg: the card in dataset a was refused; using the one in b, which may be older") {
		t.Errorf("report: %+v", r)
	}
	db := open(t, home)
	if row, err := db.Get("e/pkg"); err != nil || !row.Fallback || row.Summary != "old" {
		t.Errorf("e/pkg: %+v, %v", row, err)
	}
	// The refused line said yanked. That outlives the unreadable card.
	if row, err := db.Get("e/held"); err != nil || row.Status != "yanked" {
		t.Errorf("e/held: %+v, %v", row, err)
	}
}

func TestBuildRemovesStaleTemporaryFiles(t *testing.T) {
	home := t.TempDir()
	stale, fresh := filepath.Join(home, "index-1.sqlite.tmp"), filepath.Join(home, "index-2.sqlite.tmp")
	for _, p := range []string{stale, fresh} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	build(t, home)
	if _, err := os.Stat(stale); err == nil {
		t.Error("the stale file is still there")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("the file of a build that may be running is gone")
	}
}

func TestCurrent(t *testing.T) {
	home := t.TempDir()
	check := func(want bool) {
		t.Helper()
		if got, err := index.Current(home, options(t, home).Sources); err != nil || got != want {
			t.Errorf("Current = %v, %v; want %v", got, err, want)
		}
	}
	check(false)
	indextest.Write(t, home, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("a/one", "s")}})
	build(t, home)
	check(true)
	indextest.Write(t, home, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("a/two", "s")}})
	check(false)
}
