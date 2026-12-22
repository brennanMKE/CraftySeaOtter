package builtin

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"gopkg.in/yaml.v3"
)

var (
	day1 = time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	day2 = day1.AddDate(0, 0, 7)
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func mustSeed(t *testing.T, s string) *Seed {
	t.Helper()
	seed, err := ParseSeed([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return seed
}

func hasIssue(issues []Issue, kind IssueKind, id, text string) bool {
	return slices.ContainsFunc(issues, func(i Issue) bool {
		return i.Kind == kind && i.ID == id && strings.Contains(i.Message, text)
	})
}

func byID(cards []*card.Card) map[string]*card.Card {
	m := map[string]*card.Card{}
	for _, c := range cards {
		m[c.PackageID] = c
	}
	return m
}

func testCard() *card.Card {
	return &card.Card{
		Schema: 1, Kind: card.KindStdlib, PackageID: "stdlib:go/net/http", Name: "net/http", Summary: "HTTP.",
		Keywords: []string{"http"}, Availability: map[string]card.Availability{"go": {Introduced: "1.0"}},
		SourceIndex: &card.SourceIndex{Name: "go-api"}, Status: card.StatusActive,
	}
}

func TestWriteObservedAt(t *testing.T) {
	dir := t.TempDir()
	write := func(c *card.Card, now time.Time) WriteResult {
		t.Helper()
		res, issues, err := Write(dir, []*card.Card{c}, now)
		if err != nil || len(issues) > 0 {
			t.Fatal(err, issues)
		}
		return res
	}
	observed := func() string {
		t.Helper()
		c, err := card.Decode([]byte(readTree(t, dir)["stdlib/go/net/http.json"]))
		if err != nil {
			t.Fatal(err)
		}
		return c.SourceIndex.ObservedAt
	}
	const first, second = "2026-12-01T03:00:00Z", "2026-12-08T03:00:00Z"

	if res := write(testCard(), day1); res.Written != 1 {
		t.Fatalf("first run: %+v", res)
	}
	before := readTree(t, dir)
	if res := write(testCard(), day2); res.Written != 0 || res.Unchanged != 1 {
		t.Errorf("second run: %+v", res)
	}
	if !maps.Equal(before, readTree(t, dir)) {
		t.Error("a second run that finds nothing new changed a file")
	}

	c := testCard()
	c.Keywords = []string{"http", "server"}
	if res := write(c, day2); res.Written != 1 || observed() != first {
		t.Errorf("keyword change: %+v, observed_at %s, want %s", res, observed(), first)
	}
	c.Availability = map[string]card.Availability{"go": {Introduced: "1.0", Deprecated: "1.30"}}
	c.Status = card.StatusDeprecated
	if res := write(c, day2); res.Written != 1 || observed() != second {
		t.Errorf("fact change: %+v, observed_at %s, want %s", res, observed(), second)
	}
}

func TestWriteRefusesAndReportsStale(t *testing.T) {
	dir := t.TempDir()
	other := testCard()
	other.PackageID, other.Name = "stdlib:go/fmt", "fmt"
	if _, _, err := Write(dir, []*card.Card{testCard(), other}, day1); err != nil {
		t.Fatal(err)
	}
	before := readTree(t, dir)

	bad := testCard()
	bad.Summary = "See https://elsewhere.example/page."
	res, issues, err := Write(dir, []*card.Card{bad}, day2)
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 0 || !hasIssue(issues, Refused, "stdlib:go/net/http", "link") {
		t.Errorf("%+v %v", res, issues)
	}
	if !hasIssue(issues, Stale, "stdlib/go/fmt.json", "") {
		t.Errorf("no stale issue: %v", issues)
	}
	if !maps.Equal(before, readTree(t, dir)) {
		t.Error("a refused or stale card changed a file")
	}

	if _, _, err := Write(dir, []*card.Card{testCard(), testCard()}, day2); err == nil {
		t.Error("the same card twice was accepted")
	}
	pkg := testCard()
	pkg.PackageID = "owner/name"
	if _, _, err := Write(dir, []*card.Card{pkg}, day2); err == nil {
		t.Error("a package id was accepted")
	}
}

// TestLedger checks the cards and seed lists committed to this repo. It doesn't
// rebuild them, so it needs no toolchain version, SDK or network.
func TestLedger(t *testing.T) {
	files := readTree(t, "../ledger/builtin")
	entries := map[string]Entry{}
	for file, prefix := range map[string]string{
		"../ledger/seeds/stdlib/go.yaml":       "stdlib:go/",
		"../ledger/seeds/platforms/apple.yaml": "platform:apple/",
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range mustSeed(t, string(b)).Entries() {
			name := e.Name
			if prefix == "platform:apple/" {
				name = strings.ReplaceAll(name, "/", ".")
			}
			entries[prefix+name] = e
		}
	}
	keywords, catalogue := vocabulary(t)
	for _, id := range catalogue {
		if p, err := Path(id); err != nil || files[p] == "" {
			t.Errorf("modules.yaml names %s, which has no card", id)
		}
	}
	total := 0
	for name, data := range files {
		total += len(data)
		c, err := card.Decode([]byte(data))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if ps := append(c.Validate(), c.Check(card.Policy{Keywords: keywords})...); len(ps) > 0 {
			t.Errorf("%s: %v", name, ps)
		}
		if b, err := c.Canonical(); err != nil || !bytes.Equal(b, []byte(data)) {
			t.Errorf("%s is not in canonical form", name)
		}
		if p, err := Path(c.PackageID); err != nil || p != name {
			t.Errorf("%s holds %s", name, c.PackageID)
		}
		e, ok := entries[c.PackageID]
		if !ok {
			t.Errorf("%s is not in a seed list", c.PackageID)
			continue
		}
		delete(entries, c.PackageID)
		if !slices.Equal(c.Keywords, e.Keywords) || !reflect.DeepEqual(c.Guidance, e.Guidance.card()) {
			t.Errorf("%s differs from its seed entry; run otto-builtin", c.PackageID)
		}
		if e.Guidance != nil {
			checkRecorded(t, e.Guidance.Check)
		}
	}
	for id := range entries {
		t.Errorf("%s has no card; run otto-builtin", id)
	}
	if total > 2<<20 {
		t.Errorf("the cards take %d bytes", total)
	}
}

// vocabulary returns the ledger's keywords, and the ids of Apple and Go
// built-ins that its module catalogue names.
func vocabulary(t *testing.T) (keywords, ids []string) {
	t.Helper()
	var vocab struct {
		Keywords []struct{ Keyword string }
	}
	var catalogue struct {
		Modules []struct{ Builtins map[string][]string }
	}
	for file, v := range map[string]any{"keywords.yaml": &vocab, "modules.yaml": &catalogue} {
		b, err := os.ReadFile(filepath.Join("../ledger/vocab", file))
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range vocab.Keywords {
		keywords = append(keywords, k.Keyword)
	}
	for _, m := range catalogue.Modules {
		ids = append(ids, m.Builtins["apple"]...)
		ids = append(ids, m.Builtins["go"]...)
	}
	if len(keywords) == 0 || len(ids) == 0 {
		t.Fatal("the vocabulary is empty")
	}
	return keywords, ids
}

// checkRecorded requires a check that can fail: below builtin/checks/go a Go
// test, which "go test ./..." runs, and elsewhere a program and a recorded run in
// which every claim held.
func checkRecorded(t *testing.T, dir string) {
	t.Helper()
	if !strings.HasPrefix(dir, "builtin/checks/") {
		t.Errorf("check %q is not below builtin/checks", dir)
		return
	}
	if strings.HasPrefix(dir, "builtin/checks/go/") {
		if tests, err := filepath.Glob(filepath.Join("..", dir, "*_test.go")); err != nil || len(tests) == 0 {
			t.Errorf("%s has no Go test: %v", dir, err)
		}
		return
	}
	if _, err := os.Stat(filepath.Join("..", dir, "main.swift")); err != nil {
		t.Error(err)
	}
	b, err := os.ReadFile(filepath.Join("..", dir, "expected.txt"))
	if err != nil {
		t.Error(err)
	} else if !strings.HasPrefix(string(b), "ok ") || strings.Contains(string(b), "FAIL") {
		t.Errorf("%s: the recorded run did not pass", dir)
	}
}
