// Package indextest builds synced home directories for tests and benchmarks.
package indextest

import (
	"cmp"
	"crypto/ed25519"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
)

//go:embed testdata/*.yaml
var vocab embed.FS

// Dataset is the content of one synced dataset.
type Dataset struct {
	Cards   []*card.Card
	Signals []string // lines of signals.jsonl
	NoVocab bool
}

// Write lays out a dataset under home as a sync leaves it, and returns the
// hashes of its cards by package id. The manifest is signed by the test key of the
// dataset's source. If the config has no such source, Write adds it: public, or one
// named after the company. It trusts the key and subscribes to the dataset.
func Write(t testing.TB, home, id string, ds Dataset) map[string]string {
	t.Helper()
	dir := dataset.Path(home, id)
	cards := filepath.Join(home, "cards")
	for _, d := range []string{dir, cards} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hashes := map[string]string{}
	var index strings.Builder
	for _, c := range ds.Cards {
		data, err := c.Canonical()
		if err != nil {
			t.Fatal(err)
		}
		hash, err := c.Hash()
		if err != nil {
			t.Fatal(err)
		}
		hashes[c.PackageID] = hash
		write(filepath.Join(cards, hash+".json"), data)
		line, err := json.Marshal(map[string]any{
			"package_id": c.PackageID, "card_hash": hash, "tags": c.Tags, "keywords": c.Keywords, "status": c.Status,
		})
		if err != nil {
			t.Fatal(err)
		}
		index.Write(append(line, '\n'))
	}
	write(filepath.Join(dir, "index.jsonl"), []byte(index.String()))
	write(filepath.Join(dir, "signals.jsonl"), []byte(strings.Join(ds.Signals, "\n")))
	if !ds.NoVocab {
		for _, name := range []string{"keywords.yaml", "modules.yaml", "blueprints.yaml"} {
			data, err := vocab.ReadFile("testdata/" + name)
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(dir, name), data)
		}
	}
	subscribe(t, home, id)
	manifest := dataset.NewManifest(id, 1, time.Now(), len(ds.Cards), dataset.NewBaseRef(id, "test", []byte("not kept")), nil)
	raw, err := dataset.Sign(manifest, Key(t, home, id))
	if src := source(t, home, id); src.Unsigned {
		if raw, err = dataset.MarshalUnsigned(manifest); err == nil {
			err = accept(home, src.Name, id, manifest.Serial)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(dir, "manifest.json"), raw)
	return hashes
}

// accept records an unsigned manifest in state.json, as a sync does.
func accept(dir, source, id string, serial int64) error {
	state, err := home.ReadState(dir)
	if err != nil {
		return err
	}
	return state.Accept(dir, source, id, serial, true, time.Now())
}

func source(t testing.TB, dir, id string) *home.Source {
	t.Helper()
	src, err := Config(t, dir).SourceOf(home.Subscription{Dataset: id})
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// Config reads the config in dir, without the system's or the environment's.
func Config(t testing.TB, dir string) *home.Config {
	t.Helper()
	cfg, err := home.Load(dir, filepath.Join(dir, "no-system-config"), "")
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// Key returns the key that signs the dataset's source, which is only for tests.
func Key(t testing.TB, dir, id string) ed25519.PrivateKey {
	t.Helper()
	seed := sha256.Sum256([]byte("test key of " + source(t, dir, id).Name))
	return ed25519.NewKeyFromSeed(seed[:])
}

func subscribe(t testing.TB, dir, id string) {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	company, _, err := dataset.ParseID(id)
	check(err)
	cfg := Config(t, dir)
	if cfg.Supplier(company) == nil {
		name := cmp.Or(company, home.PublicSource)
		check(home.AddSource(dir, home.Source{Name: name, URL: "/nowhere", Priority: home.DefaultPriority(name)}))
		cfg = Config(t, dir)
	}
	if src := cfg.Supplier(company); !src.Unsigned {
		_, err = home.TrustKeys(dir, src.Name, []ed25519.PublicKey{Key(t, dir, id).Public().(ed25519.PublicKey)})
		check(err)
	}
	if !slices.ContainsFunc(cfg.Datasets, func(s home.Subscription) bool { return s.Dataset == id }) {
		check(home.AddDataset(dir, id, ""))
	}
}

const commit = "0123456789abcdef0123456789abcdef01234567"

// Package returns an active Go package for Linux with a release on 2026-12-01.
func Package(id, summary string, keywords ...string) *card.Card {
	repo := "https://github.com/" + id
	if _, path, ok := strings.Cut(id, ":"); ok { // a company's id
		repo = "https://" + path
	}
	return &card.Card{
		Schema: 1, Kind: card.KindPackage, PackageID: id, Name: id[strings.LastIndex(id, "/")+1:], Summary: summary,
		Repo: repo, License: "MIT", Status: card.StatusActive, Keywords: keywords,
		Tags:    &card.Tags{Lang: []string{"go"}, Platform: []string{"linux"}, Runtime: []string{"server"}},
		Docs:    &card.Docs{Readme: "README.md", Agents: "AGENTS.md"},
		Install: []card.Install{{Ecosystem: "go", Command: "go get " + strings.TrimPrefix(repo, "https://") + "@v1.5.0"}},
		Release: &card.Release{
			Tag: "v1.5.0", Commit: commit, Date: "2026-12-01T00:00:00Z", NotesURL: repo + "/releases/tag/v1.5.0",
			Previous: []card.PreviousRelease{{Tag: "v1.4.2", Commit: "89abcdef0123456789abcdef0123456789abcdef", Date: "2026-11-02T10:30:00Z"}},
		},
	}
}

// Platform returns a built-in Swift framework that appeared in the given
// version of macOS.
func Platform(id, summary, macOS string, keywords ...string) *card.Card {
	return &card.Card{
		Schema: 1, Kind: card.KindPlatform, PackageID: id, Name: id[strings.LastIndex(id, "/")+1:], Summary: summary,
		Vendor: "apple", Status: card.StatusActive, Keywords: keywords,
		DocsURL:      "https://developer.apple.com/documentation/",
		Tags:         &card.Tags{Lang: []string{"swift"}, Platform: []string{"macos"}},
		Use:          []card.Use{{Lang: "swift", Import: "import Example"}},
		Availability: map[string]card.Availability{"macos": {Introduced: macOS}},
		SourceIndex:  &card.SourceIndex{Name: "apple-docs", ObservedAt: "2026-12-19T03:00:00Z"},
		Guidance:     &card.Guidance{UseWhen: []string{"An Apple-only app"}, AvoidWhen: []string{"The same code must run on Linux"}, Source: card.SourceEvaluator},
	}
}

// Signal returns a line of signals.jsonl observed on 2026-12-19.
func Signal(id string, stars, dependents, commits int, lastRelease, pushed string, archived bool) string {
	return fmt.Sprintf(`{"package_id":%q,"stars":%d,"forks":3,"open_issues":1,"created_at":"2020-03-02","pushed_at":%q,"last_release_date":%q,"releases_12m":2,"commits_90d":%d,"contributors_12m":2,"dependents_public":%d,"reported_users":1,"owner":"x","repo_node_id":"R_1","archived":%t,"observed_at":"2026-12-19T03:00:00Z"}`,
		id, stars, pushed, lastRelease, commits, dependents, archived)
}

// Generate returns a dataset of n varied cards with signals.
func Generate(n int) Dataset {
	pick := func(i int, list ...string) string { return list[i%len(list)] }
	var ds Dataset
	for i := range n {
		keyword := pick(i, "auth", "passkeys", "oidc", "sessions", "networking", "http-client", "crypto", "hashing", "persistence", "storage", "logging")
		summary := fmt.Sprintf("%s %s for %s apps, with %s and %s support.", pick(i/3, "Small", "Fast", "Typed", "Complete"), keyword,
			pick(i/7, "Go web", "command-line", "desktop", "mobile"), pick(i/11, "streaming", "retry", "cache", "passkey"), pick(i/13, "tracing", "metrics", "testing"))
		var c *card.Card
		if i%20 == 0 {
			c = Platform(fmt.Sprintf("platform:apple/kit%d", i), summary, fmt.Sprintf("%d.0", 10+i%7), keyword)
		} else {
			id := fmt.Sprintf("owner%d/pkg-%d", i%997, i)
			c = Package(id, summary, keyword, pick(i/5, "signing", "logging", "storage"))
			c.Tags.Lang = []string{pick(i, "go", "swift", "rust")}
			c.Tags.Platform = []string{"linux", "macos", "windows"}[:1+i%3]
			c.Guidance = &card.Guidance{WrittenForRelease: "v1.5.0", Source: card.SourceRepo,
				UseWhen:   []string{"A service needs " + keyword + " without a hosted provider", "The team already runs " + pick(i, "PostgreSQL", "Redis", "SQLite")},
				AvoidWhen: []string{"The app has no server", "Only one " + pick(i, "request", "user", "file") + " is handled at a time"},
				Pitfalls:  []string{"Set a timeout: the default is none", "Close the client when the program stops"}}
			ds.Signals = append(ds.Signals, Signal(id, i*7%5000, i*13%900, i%40, pick(i, "2026-11-01", "2025-12-01", "2023-01-01"), "2026-12-01", i%50 == 1))
		}
		ds.Cards = append(ds.Cards, c)
	}
	return ds
}
