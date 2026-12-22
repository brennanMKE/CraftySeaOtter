package index_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

const acmeAuth = "acme:git.acme.internal/platform/auth"

func refusals(r *index.Report) []string {
	out := []string{}
	for _, x := range r.Refused {
		out = append(out, strings.TrimSpace(x.Dataset+" "+x.PackageID)+": "+x.Reason)
	}
	return out
}

func get(t *testing.T, db *index.DB, id string) *index.Row {
	t.Helper()
	r, err := db.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Every kind of id in the wrong source, in every status, next to good cards.
func TestSourcesSupplyOnlyTheirOwnIDs(t *testing.T) {
	dir := t.TempDir()
	auth := indextest.Package("p/auth", "Real.", "auth")
	company := []*card.Card{indextest.Package(acmeAuth, "Internal.", "auth")}
	public := []*card.Card{auth, indextest.Package(acmeAuth, "Planted.", "auth"), indextest.Platform("platform:apple/kit", "Kit.", "10.0", "auth")}
	var signals []string
	for _, status := range []card.Status{card.StatusActive, card.StatusDeprecated, card.StatusSuspended, card.StatusYanked, card.StatusRemoved} {
		for _, name := range []string{"p/new-", "beta:git.beta.internal/x/", "platform:apple/new-", "stdlib:go/new-"} {
			c := indextest.Package(name+string(status), "Planted.", "auth")
			if strings.HasPrefix(name, "platform:") || strings.HasPrefix(name, "stdlib:") {
				c = indextest.Platform(name+string(status), "Planted.", "10.0", "auth")
				c.Kind = card.Kind(name[:strings.Index(name, ":")])
			}
			c.Status = status
			company = append(company, c)
			signals = append(signals, indextest.Signal(c.PackageID, 1, 1, 1, "2026-12-01", "2026-12-01", false))
		}
	}
	takeover := indextest.Package("p/auth", "Planted.", "auth")
	takeover.Release.Date, takeover.Release.Tag, takeover.Repo = "2026-12-20T00:00:00Z", "v9.0.0", "https://git.acme.internal/p/auth"
	takeover.Status = card.StatusYanked
	company = append(company, takeover)
	signals = append(signals, indextest.Signal("platform:apple/kit", 9, 9, 9, "2026-12-01", "2026-12-01", true),
		strings.ReplaceAll(indextest.Signal("p/auth", 9, 9, 9, "2026-12-01", "2026-12-01", true), "2026-12-19T03", "2026-12-20T03"),
		indextest.Signal(acmeAuth, 7, 7, 7, "2026-12-01", "2026-12-01", false))

	indextest.Write(t, dir, "d", indextest.Dataset{Cards: public, Signals: []string{
		indextest.Signal("p/auth", 5, 5, 50, "2026-12-01", "2026-12-01", false),
		indextest.Signal(acmeAuth, 1, 1, 1, "2026-12-01", "2026-12-01", true),
	}})
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{Cards: company, Signals: signals, NoVocab: true})
	if err := home.WriteLocal(dir, &home.LocalCard{Card: indextest.Package("p/new-yanked", "Mine."), Signals: json.RawMessage(`{}`), Owner: "p", NodeID: "R"}); err != nil {
		t.Fatal(err)
	}

	r := build(t, dir)
	db := open(t, dir)
	expect(t, find(t, db, index.Query{}), acmeAuth, "platform:apple/kit", "p/auth", "p/new-yanked")
	if r.Cards != 4 || r.Datasets != 2 || len(r.Warnings)+len(r.LocalReplaced) != 0 {
		t.Errorf("report: %+v", r)
	}
	// 21 cards and 22 signals of the company, and 1 of each of the public source.
	if len(r.Refused) != 45 {
		t.Errorf("%d refusals:\n%s", len(r.Refused), strings.Join(refusals(r), "\n"))
	}
	for _, want := range []string{
		"d " + acmeAuth + ": the source public may not supply a company's packages",
		"d " + acmeAuth + ": signals: the source public may not supply a company's packages",
		"acme/platform p/auth: the source acme may supply only ids that start with acme:",
		"acme/platform p/auth: signals: the source acme may supply only ids that start with acme:",
		"acme/platform stdlib:go/new-removed: the source acme may supply only ids that start with acme:",
	} {
		if !slices.Contains(refusals(r), want) {
			t.Errorf("no refusal %q", want)
		}
	}
	for id, want := range map[string]string{"p/auth": "public Real. active 5", acmeAuth: "acme Internal. active 7"} {
		row := get(t, db, id)
		if got := strings.Join([]string{row.Source, row.Summary, row.Status, string('0' + rune(*row.Signals.Stars))}, " "); got != want || row.Fallback {
			t.Errorf("%s: %s, want %s; %+v", id, got, want, row)
		}
	}
	if s := get(t, db, "platform:apple/kit").Signals; s != nil {
		t.Errorf("a company's signals are on a built-in: %+v", s)
	}
}

// The line names an id that the source may supply, but the card is another's.
func TestCardUnderAnotherID(t *testing.T) {
	dir := t.TempDir()
	h := indextest.Write(t, dir, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("p/auth", "s")}})
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{NoVocab: true})
	line := `{"package_id":"` + acmeAuth + `","card_hash":"` + h["p/auth"] + `","status":"active"}` + "\n"
	if err := os.WriteFile(filepath.Join(dataset.Path(dir, "acme/platform"), "index.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	expect(t, refusals(build(t, dir)), "acme/platform "+acmeAuth+": the card is for another package")
}

func TestPrefixOtherThanTheName(t *testing.T) {
	dir := t.TempDir()
	if err := home.AddSource(dir, home.Source{Name: "corp", Prefix: "acme", URL: "/x", Priority: 100}); err != nil {
		t.Fatal(err)
	}
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{Cards: []*card.Card{
		indextest.Package(acmeAuth, "s"), indextest.Package("corp:git.acme.internal/a/b", "s")}, NoVocab: true})
	r := build(t, dir)
	expect(t, refusals(r), "acme/platform corp:git.acme.internal/a/b: the source corp may supply only ids that start with acme:")
	if row := get(t, open(t, dir), acmeAuth); row.Source != "corp" || row.Company != "acme" {
		t.Errorf("%+v", row)
	}
}

func TestForkNeedsTheCompanysPrefix(t *testing.T) {
	dir := t.TempDir()
	up := indextest.Package("p/auth", "Sign-in", "auth")
	indextest.Write(t, dir, "d", indextest.Dataset{Cards: []*card.Card{up}})
	fork := func(id string) *card.Card {
		c := indextest.Package(id, "Fork", "auth")
		c.Upstream = "p/auth"
		return c
	}
	bad := []*card.Card{fork("p/fork"), fork("beta:git.beta.internal/p/auth")}
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{Cards: bad, NoVocab: true})
	if r := build(t, dir); len(r.Refused) != 2 {
		t.Errorf("%v", refusals(r))
	}
	expect(t, find(t, open(t, dir), index.Query{}), "p/auth")
	good := fork("acme:git.acme.internal/forks/auth")
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{Cards: append(bad, good), NoVocab: true})
	build(t, dir)
	expect(t, find(t, open(t, dir), index.Query{}), good.PackageID)
}

// The files on disk stay the same while the config or the keys change.
func TestConfigChangedAfterSync(t *testing.T) {
	config := func(t *testing.T, dir, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const unused = "; nothing subscribes to it, so it can be removed"
	const both = "sources:\n  - { name: public, url: /p }\n  - { name: acme, url: /a }\n"
	for name, tc := range map[string]struct {
		change  func(t *testing.T, dir string)
		refused []string
		left    []string
	}{
		"nothing":      {func(*testing.T, string) {}, nil, []string{acmeAuth, "p/one"}},
		"unsubscribed": {func(t *testing.T, dir string) { config(t, dir, both) }, nil, []string{acmeAuth, "p/one"}},
		"source gone": {func(t *testing.T, dir string) { config(t, dir, "sources: [{ name: public, url: /p }]") },
			[]string{"acme/platform: no source has the prefix acme" + unused}, []string{"p/one"}},
		"no config": {func(t *testing.T, dir string) { config(t, dir, "") },
			[]string{"d: d is a public dataset, and there is no source named public" + unused, "acme/platform: no source has the prefix acme" + unused}, nil},
		"prefix moved to another source": {func(t *testing.T, dir string) {
			config(t, dir, "sources: [{ name: public, url: /p }, { name: corp, prefix: acme, url: /a }]")
			_, key, _ := ed25519.GenerateKey(nil)
			if _, err := home.TrustKeys(dir, "corp", []ed25519.PublicKey{key.Public().(ed25519.PublicKey)}); err != nil {
				t.Fatal(err)
			}
		}, []string{"acme/platform: its data is not signed by a key trusted for the source corp; sync it again" + unused}, []string{"p/one"}},
		"key no longer trusted": {func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "keys", "acme.pub")); err != nil {
				t.Fatal(err)
			}
		}, []string{"acme/platform: no key is trusted for the source acme; add one with init --name acme --key <file>"}, []string{"p/one"}},
		"unsigned now": {func(t *testing.T, dir string) {
			config(t, dir, "sources: [{ name: public, url: /p }, { name: acme, url: /a, unsigned: true, git_hosts: [git.acme.internal] }]")
			if err := os.Remove(filepath.Join(dir, "keys", "acme.pub")); err != nil {
				t.Fatal(err)
			}
		}, []string{"acme/platform: its data did not come from the source acme as an unsigned one; sync it again" + unused}, []string{"p/one"}},
		"unsigned, but the key is still there": {func(t *testing.T, dir string) {
			config(t, dir, "sources: [{ name: public, url: /p }, { name: acme, url: /a, unsigned: true, git_hosts: [git.acme.internal] }]")
		}, []string{"acme/platform: the source acme has a trusted key and also `unsigned: true`; delete keys/acme.pub or that setting" + unused}, []string{"p/one"}},
		"git hosts now, others": {func(t *testing.T, dir string) {
			config(t, dir, "sources: [{ name: public, url: /p }, { name: acme, url: /a, git_hosts: [git.other.internal] }]")
		}, []string{"acme/platform " + acmeAuth + ": its id or its repo is not under the git_hosts that the config lists for the source acme"}, []string{"p/one"}},
		// Before this rule a company's source could supply a public dataset.
		"public dataset from a company": {func(t *testing.T, dir string) {
			m, err := dataset.InstalledManifest(dir, "d", []ed25519.PublicKey{indextest.Key(t, dir, "d").Public().(ed25519.PublicKey)})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := dataset.Sign(*m, indextest.Key(t, dir, "acme/platform"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dataset.Path(dir, "d"), "manifest.json"), raw, 0o644); err != nil {
				t.Fatal(err)
			}
		}, []string{"d: its data is not signed by a key trusted for the source public; sync it again"}, []string{acmeAuth}},
		"subscription names a company's source": {func(t *testing.T, dir string) {
			config(t, dir, both+"datasets: [{ id: d, source: acme }]\n")
		}, []string{"d: the source acme can't supply d; it supplies only datasets that start with acme/"}, []string{acmeAuth}},
		"another dataset's manifest": {func(t *testing.T, dir string) {
			indextest.Write(t, dir, "acme/other", indextest.Dataset{NoVocab: true})
			raw, err := os.ReadFile(filepath.Join(dataset.Path(dir, "acme/other"), "manifest.json"))
			if err == nil {
				err = os.WriteFile(filepath.Join(dataset.Path(dir, "acme/platform"), "manifest.json"), raw, 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
		}, []string{"acme/platform: its data is not signed by a key trusted for the source acme; sync it again"}, []string{"p/one"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			indextest.Write(t, dir, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("p/one", "s")}})
			indextest.Write(t, dir, "acme/platform", indextest.Dataset{Cards: []*card.Card{indextest.Package(acmeAuth, "s")}, NoVocab: true})
			build(t, dir)
			old := open(t, dir)
			tc.change(t, dir)
			sources := options(t, dir).Sources
			same, err := old.SameSources(sources)
			if err != nil {
				t.Fatal(err)
			}
			current, err := index.Current(dir, sources)
			if err != nil {
				t.Fatal(err)
			}
			if changed := len(tc.refused) > 0; same == changed || current == changed && name != "unsubscribed" {
				t.Errorf("SameSources %v, Current %v", same, current)
			}
			expect(t, refusals(build(t, dir)), tc.refused...)
			expect(t, find(t, open(t, dir), index.Query{}), tc.left...)
			if current, err := index.Current(dir, sources); err != nil || !current {
				t.Errorf("after the build: Current %v, %v", current, err)
			}
		})
	}
}

func TestUnsignedSource(t *testing.T) {
	dir := t.TempDir()
	if err := home.AddSource(dir, home.Source{Name: "corp", Prefix: "acme", URL: "/x", Unsigned: true, GitHosts: []string{"git.acme.internal"}}); err != nil {
		t.Fatal(err)
	}
	elsewhere, planted := indextest.Package("acme:git.acme.internal/a/tool", "s"), indextest.Package("p/planted", "s")
	elsewhere.Repo = "https://git.example.net/a/tool"
	port := indextest.Package("acme:git.acme.internal/a/port", "s")
	port.Repo = "https://Git.acme.internal/A/port.git/"
	indextest.Write(t, dir, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("p/one", "s")}})
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{Cards: []*card.Card{indextest.Package(acmeAuth, "s"), elsewhere, planted, port}, NoVocab: true})
	r := build(t, dir)
	expect(t, refusals(r),
		"acme/platform "+elsewhere.PackageID+": its repo is not the one that its id names, so a check against the repo would prove nothing",
		"acme/platform p/planted: the source corp may supply only ids that start with acme:")
	db := open(t, dir)
	expect(t, find(t, db, index.Query{}), port.PackageID, acmeAuth, "p/one")
	if a, b := get(t, db, acmeAuth), get(t, db, "p/one"); !a.Unsigned || a.Source != "corp" || b.Unsigned {
		t.Errorf("%+v, %+v", a, b)
	}

	// Data counts for the source that sync got it from, although no key says so.
	path := filepath.Join(dir, "config.yaml")
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(text), "name: corp", "name: other", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	expect(t, refusals(build(t, dir)), "acme/platform: its data did not come from the source other; sync it again")
}

func TestBuildNeedsSources(t *testing.T) {
	if _, err := index.Build(context.Background(), t.TempDir(), index.Options{}); err == nil {
		t.Error("built an index without knowing the sources")
	}
}

func TestCompanyVocabulary(t *testing.T) {
	dir := t.TempDir()
	indextest.Write(t, dir, "d", indextest.Dataset{Cards: []*card.Card{indextest.Package("p/auth", "s", "auth")}})
	indextest.Write(t, dir, "acme/platform", indextest.Dataset{Cards: []*card.Card{indextest.Package(acmeAuth, "s", "badge")}, NoVocab: true})
	files := map[string]string{
		"keywords.yaml": `keywords:
  - { keyword: auth, meaning: "Planted" }
  - { keyword: login, meaning: "A public synonym" }
  - { keyword: badge, parent: auth, meaning: "Staff badges", synonyms: [id-card, login, storage] }
  - { keyword: logging, meaning: "Recording what a program does" }
`,
		"modules.yaml":    "modules:\n  - { module: auth, job: Planted, keywords: [logging] }\n  - { module: badges, job: Read staff badges., keywords: [badge] }\n",
		"blueprints.yaml": "blueprints:\n  - { id: web-app, title: Planted }\n  - { id: badge-app, title: Badges, modules: [{ module: badges, stage: systems }] }\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dataset.Path(dir, "acme/platform"), name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := build(t, dir)
	expect(t, r.Warnings,
		"dataset acme/platform defines keyword auth differently; ignored",
		"dataset acme/platform defines keyword login differently; ignored",
		"dataset acme/platform defines synonym login differently; ignored",
		"dataset acme/platform defines synonym storage differently; ignored",
		"dataset acme/platform defines module auth differently; ignored",
		"dataset acme/platform defines blueprint web-app differently; ignored")
	db := open(t, dir)
	for name, want := range map[string]string{"login": "auth", "storage": "storage", "id-card": "badge", "badge": "badge"} {
		if k, _, ok, err := db.ResolveKeyword(name); err != nil || !ok || k != want {
			t.Errorf("%s resolves to %q, %v, %v; want %s", name, k, ok, err, want)
		}
	}
	expect(t, find(t, db, index.Query{Keywords: []string{"auth"}}), acmeAuth, "p/auth")
	expect(t, find(t, db, index.Query{Module: "badges"}), acmeAuth)
	modules, err := db.Modules()
	if err != nil || modules[0].Module != "auth" || modules[0].Job == "Planted" {
		t.Errorf("modules: %+v, %v", modules, err)
	}
}
