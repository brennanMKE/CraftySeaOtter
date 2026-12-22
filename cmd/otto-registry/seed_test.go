package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/ingest"
)

const (
	testVocab = `schema: 1
keywords:
  - { keyword: logging, meaning: x, synonyms: [structured-logging] }
  - { keyword: networking, meaning: x }
`
	testSeeds = `schema: 1
ecosystem: go
seeds:
  - { module: logging, repo: uber-go/zap, repo_id: 52034309, package: go.uber.org/zap, keywords: [logging, unknown], license: MIT, latest_tag: v1.28.0, latest_tag_date: 2026-04-28, dependents: { count: 9000, package: go.uber.org/zap, source: x } }
  - { module: networking, repo: golang/net, repo_id: 27522271, package: golang.org/x/net/v9, keywords: [networking], license: NOASSERTION, latest_tag: v0.1.0, latest_tag_date: 2026-12-09, platform: [linux] }
  - { module: logging, repo: Kolonnade/Poikile, repo_id: 1, keywords: [logging], latest_tag: v0.2.0, latest_tag_date: 2026-12-21, dependents: { count: 100, package: x, source: x } }
  - { module: logging, repo: acme/gone, repo_id: 2, keywords: [logging] }
rejected: []
`
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// signalRoutes adds the fields the recorded repos don't have.
func withFields(t *testing.T, routes map[string]json.RawMessage, repo string, fields map[string]any) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(routes[repo], &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range fields {
		m[k] = v
	}
	routes[repo], _ = json.Marshal(m)
}

func TestSeed(t *testing.T) {
	routes := recorded(t, "zap.json", "net.json", "poikile.json")
	withFields(t, routes, "/uber-go/zap", map[string]any{"topics": []string{"structured-logging", "golang", "networking"}})
	env := fakeGitHub(t, routes)
	ledger, cache := t.TempDir(), filepath.Join(t.TempDir(), "cache")
	writeFiles(t, ledger, map[string]string{"vocab/keywords.yaml": testVocab, "seeds/go.yaml": testSeeds})

	code, out, stderr := exe(t, env, "seed", "--ledger", ledger, "--cache", cache)
	if code != 0 {
		t.Fatalf("%d %s", code, stderr)
	}
	for _, want := range []string{
		"4 seeds: 2 cards added, 0 already there, 2 refused",
		"Kolonnade/Poikile: the repo has id",
		"acme/gone: ",
		`uber-go/zap: keyword "unknown" is not in the vocabulary`,
		`golang/net: the seed list has module "golang.org/x/net/v9", the card "golang.org/x/net"`,
		`golang/net: the seed list has tag "v0.1.0"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
	zap, err := readCard(filepath.Join(ledger, "cards/uber-go/zap.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(zap.Keywords, " "); got != "logging networking" {
		t.Errorf("keywords %q", got)
	}
	net, err := readCard(filepath.Join(ledger, "cards/golang/net.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(net.Tags.Platform, " "); got != "linux" {
		t.Errorf("platforms %q", got)
	}

	// The second run finds the cards. A rebuild gives the same bytes, and asks
	// GitHub nothing because the answers are fresh.
	before, _ := os.ReadFile(filepath.Join(ledger, "cards/uber-go/zap.json"))
	if _, out, _ = exe(t, env, "seed", "--ledger", ledger, "--cache", cache); !strings.Contains(out, "0 cards added, 2 already there") {
		t.Errorf("second run:\n%s", out)
	}
	if _, out, _ = exe(t, env, "seed", "--ledger", ledger, "--cache", cache, "--rebuild"); !strings.Contains(out, "2 cards added") || !strings.Contains(out, " 0 requests") {
		t.Errorf("rebuild:\n%s", out)
	}
	if after, _ := os.ReadFile(filepath.Join(ledger, "cards/uber-go/zap.json")); string(after) != string(before) {
		t.Error("a rebuild gave other bytes")
	}
	if code, _, _ := exe(t, env, "seed", "--ledger", ledger, "--cache", filepath.Join("testdata", "cache")); code == 0 {
		t.Error("put the cache in the repo")
	}
}

func TestSeedCriteria(t *testing.T) {
	seeds := strings.Replace(testSeeds, "repo_id: 1,", "repo_id: 1448589898,", 1)
	for want, fields := range map[string]map[string]any{
		"is archived":             {"archived": true},
		"is a fork":               {"fork": true},
		"less than 12 months old": {"created_at": "2026-11-06T00:00:00Z"},
		"dependents are too few":  {"created_at": "2020-01-01T00:00:00Z", "stargazers_count": 999},
		"the repo is private":     {"created_at": "2020-01-01T00:00:00Z", "stargazers_count": 1000, "private": true},
	} {
		routes := recorded(t, "poikile.json")
		fields["id"] = 1448589898
		withFields(t, routes, "/Kolonnade/Poikile", fields)
		ledger := t.TempDir()
		s := seeds
		if want == "dependents are too few" {
			s = strings.Replace(s, "count: 100,", "count: 99,", 1)
		}
		writeFiles(t, ledger, map[string]string{"vocab/keywords.yaml": testVocab, "seeds/go.yaml": s})
		_, out, _ := exe(t, fakeGitHub(t, routes), "seed", "--ledger", ledger, "--cache", t.TempDir(), "--only", "kolonnade/poikile")
		if !strings.Contains(out, want) {
			t.Errorf("want %q:\n%s", want, out)
		}
	}
}

func TestSeedStopsAtTheRateLimit(t *testing.T) {
	limited := true
	routes := recorded(t, "zap.json")
	env := fakeGitHub(t, routes)
	inner := http.DefaultTransport
	env.github.Client = roundTripper(func(r *http.Request) (*http.Response, error) {
		if limited && strings.Contains(r.URL.Path, "/languages") {
			w := httptest.NewRecorder()
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(403)
			return w.Result(), nil
		}
		return inner.RoundTrip(r)
	})
	ledger, cache := t.TempDir(), t.TempDir()
	writeFiles(t, ledger, map[string]string{"vocab/keywords.yaml": testVocab, "seeds/go.yaml": testSeeds})
	code, out, stderr := exe(t, env, "seed", "--ledger", ledger, "--cache", cache)
	if code != 1 || !strings.Contains(stderr, "to go on") || !strings.Contains(out, "0 refused") {
		t.Errorf("%d %s %s", code, out, stderr)
	}
	limited = false
	if _, out, _ = exe(t, env, "seed", "--ledger", ledger, "--cache", cache); !strings.Contains(out, "1 cards added") {
		t.Errorf("after the limit:\n%s", out)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSignals(t *testing.T) {
	node, owner := "R_1", "uber-go"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"data":{"r0":{"id":"` + node + `","name":"zap","owner":{"login":"` + owner + `"},"stargazerCount":5}}}`))
	}))
	defer srv.Close()
	env := environment{github: ingest.Options{BaseURL: srv.URL, Token: "secret-token"}, now: func() time.Time { return testNow }}
	ledger := t.TempDir()
	zap, err := os.ReadFile("../../ingest/testdata/zap.card.json")
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, ledger, map[string]string{"seeds/go.yaml": testSeeds, "cards/uber-go/zap.json": string(zap)})
	signals := func() string {
		data, _ := os.ReadFile(filepath.Join(ledger, signalsName))
		return string(data)
	}
	if code, out, stderr := exe(t, env, "signals", "--ledger", ledger); code != 0 || !strings.Contains(out, "signals for 1 of 1") {
		t.Fatalf("%d %s %s", code, out, stderr)
	}
	if s := signals(); !strings.Contains(s, `"dependents_public":9000`) || !strings.Contains(s, `"stars":5`) || !strings.Contains(s, `"repo_node_id":"R_1"`) {
		t.Error(s)
	}
	node = "R_2"
	if _, out, _ := exe(t, env, "signals", "--ledger", ledger); !strings.Contains(out, "SUSPENDED") {
		t.Error(out)
	}
	if s := signals(); !strings.Contains(s, `"repo_node_id":"R_1"`) {
		t.Errorf("forgot the stored identity: %s", s)
	}
	c, err := readCard(filepath.Join(ledger, "cards/uber-go/zap.json"))
	if err != nil || c.Status != card.StatusSuspended {
		t.Errorf("%+v, %v", c, err)
	}
}
