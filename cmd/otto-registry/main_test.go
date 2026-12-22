package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/ingest"
)

var testNow = time.Date(2026, 12, 21, 15, 4, 5, 0, time.UTC)

// fakeGitHub answers from routes, a map from "/<owner>/<name><path>" to JSON.
func fakeGitHub(t *testing.T, routes map[string]json.RawMessage) environment {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uri := strings.TrimPrefix(r.URL.RequestURI(), "/repos")
		if body, ok := routes[uri]; ok {
			w.Write(body)
		} else if strings.Contains(uri, "/commits?") || strings.Contains(uri, "/pulls?") || strings.Contains(uri, "/tags?") {
			w.Write([]byte("[]"))
		} else {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return environment{
		github: ingest.Options{BaseURL: srv.URL, Token: "secret-token"},
		proxy:  ingest.Options{BaseURL: srv.URL + "/proxy"},
		now:    func() time.Time { return testNow },
	}
}

// recorded reads ingest's recorded responses.
func recorded(t *testing.T, names ...string) map[string]json.RawMessage {
	t.Helper()
	routes := map[string]json.RawMessage{}
	for _, n := range names {
		data, err := os.ReadFile("../../ingest/testdata/" + n)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &routes); err != nil {
			t.Fatal(err)
		}
	}
	return routes
}

func exe(t *testing.T, env environment, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, &out, &errOut, env)
	if strings.Contains(out.String()+errOut.String(), "secret-token") {
		t.Error("the output holds the token")
	}
	return code, out.String(), errOut.String()
}

func TestBuildThenAdd(t *testing.T) {
	forge := fakeGitHub(t, recorded(t, "poikile.json"))
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }
	os.WriteFile(path("edit.yaml"), []byte("summary: Stores photos.\nkeywords: [storage]\n"), 0o644)

	code, old, stderr := exe(t, forge, "card", "build", "Kolonnade/Poikile", "--signals", path("signals.json"))
	if code != 0 || !strings.Contains(old, `"tag":"v0.1.0"`) {
		t.Fatalf("%d %s %s", code, old, stderr)
	}
	if s, err := os.ReadFile(path("signals.json")); err != nil || !strings.Contains(string(s), `"repo_node_id":"R_kgDOVku6Sg"`) {
		t.Errorf("signals %s, %v", s, err)
	}
	code, out, stderr := exe(t, forge, "card", "build", "--tag", "v0.2.0", "Kolonnade/Poikile", "--edit", path("edit.yaml"))
	if code != 0 || !strings.Contains(stderr, "no published release") {
		t.Fatalf("%d %s", code, stderr)
	}
	c, err := card.Decode([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if canon, _ := c.Canonical(); string(canon) != out || c.Summary != "Stores photos." {
		t.Errorf("not canonical: %s", out)
	}
	os.WriteFile(path("card.json"), []byte(out), 0o644)

	code, refreshed, stderr := exe(t, forge, "card", "build", "Kolonnade/Poikile", "--previous", path("card.json"), "--node-id", "R_kgDOVku6Sg")
	if code != 0 || refreshed != out {
		t.Errorf("refresh: %d %s %s", code, refreshed, stderr)
	}
	code, refreshed, stderr = exe(t, forge, "card", "build", "Kolonnade/Poikile", "--previous", path("card.json"), "--node-id", "R_other")
	if code != 0 || !strings.Contains(refreshed, `"status":"suspended"`) || !strings.Contains(stderr, "suspended") {
		t.Errorf("suspend: %d %s %s", code, refreshed, stderr)
	}

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test")
	}
	ledger := path("ledger")
	if err := exec.Command("git", "init", "-q", ledger).Run(); err != nil {
		t.Fatal(err)
	}
	code, out, stderr = exe(t, forge, "ledger", "add", path("card.json"), "--repo", ledger)
	if code != 0 || !strings.Contains(out, "poikile: add at v0.2.0 (") {
		t.Errorf("%d %s %s", code, out, stderr)
	}
	if code, out, _ = exe(t, forge, "ledger", "add", path("card.json"), "--repo", ledger); code != 0 || out != "unchanged\n" {
		t.Errorf("%d %s", code, out)
	}
}

func TestErrors(t *testing.T) {
	noForge := environment{now: time.Now}
	for _, tt := range []struct {
		code int
		args []string
	}{
		{2, nil},
		{2, []string{"card"}},
		{2, []string{"card", "build"}},
		{2, []string{"card", "build", "a/b", "c/d"}},
		{2, []string{"card", "build", "a/b", "--nope"}},
		{2, []string{"card", "build", "a/b", "--previous", "x"}},
		{2, []string{"ledger", "add", "x.json"}},
		{1, []string{"card", "build", "../x"}},
		{1, []string{"ledger", "add", "missing.json", "--repo", "."}},
		{2, []string{"seed"}},
		{2, []string{"seed", "extra", "--ledger", "x"}},
		{2, []string{"signals"}},
		{2, []string{"key", "new"}},
		{2, []string{"dataset", "build", "--ledger", "x"}},
		{1, []string{"seed", "--ledger", "missing"}},
		{0, []string{"help"}},
	} {
		if code, out, stderr := exe(t, noForge, tt.args...); code != tt.code || code != 0 && (out != "" || stderr == "") {
			t.Errorf("%q: exit %d, %q, %q", tt.args, code, out, stderr)
		}
	}
	if code, out, stderr := exe(t, fakeGitHub(t, nil), "card", "build", "acme/missing"); code != 1 || out != "" || !strings.Contains(stderr, "not found") {
		t.Errorf("%d %q %q", code, out, stderr)
	}
}
