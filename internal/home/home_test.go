package home

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := WriteFile(path, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMergesConfigs(t *testing.T) {
	user, system := t.TempDir(), t.TempDir()
	const base = "sources:\n  - { name: public, url: /relay, priority: 1 }\n  - { name: acme, url: /acme }\ndatasets: [go-linux]\nbuiltins_before_private: true\n"
	put(t, filepath.Join(system, "config.yaml"), base)
	put(t, filepath.Join(user, "config.yaml"), "sources:\n  - { name: public, url: /mine }\n  - { name: beta, url: /beta, priority: 7 }\ndatasets: [go-linux, { id: tools, source: beta }]\nbuiltins_before_private: false\n")
	load := func(env string) (*Config, string) {
		t.Helper()
		c, err := Load(user, system, env)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, s := range c.Sources {
			b.WriteString(s.Name + "=" + s.URL + " ")
		}
		return c, b.String()
	}
	c, got := load("")
	if got != "public=/mine acme=/acme beta=/beta " || c.BuiltinsBeforePrivate || c.Priority("acme") != 100 || c.Priority("beta") != 7 || c.Priority("other") != 100 || c.PublicPriority() != 0 {
		t.Errorf("unlocked: %s%+v", got, c)
	}
	if len(c.Datasets) != 2 || c.Datasets[1] != (Subscription{"tools", "beta", false}) || !c.Datasets[0].System {
		t.Errorf("datasets: %+v", c.Datasets)
	}
	if _, got := load("public=/ci,acme=/ci2"); got != "public=/ci acme=/ci2 " {
		t.Errorf("OTTO_SOURCES: %s", got)
	}
	put(t, filepath.Join(system, "config.yaml"), "locked: true\n"+base)
	if c, got := load(""); got != "public=/relay acme=/acme beta=/beta " || !c.BuiltinsBeforePrivate || c.PublicPriority() != 1 || len(c.Warnings) != 1 {
		t.Errorf("locked: %s%+v", got, c)
	}
	if _, got := load("public=/ci,new=/new"); got != "public=/relay acme=/acme new=/new " {
		t.Errorf("OTTO_SOURCES and a lock: %s", got)
	}
	for _, env := range []string{"public", "../x=/y"} {
		if _, err := Load(user, system, env); err == nil {
			t.Errorf("OTTO_SOURCES=%s was accepted", env)
		}
	}
}

func TestEditsKeepTheRestOfTheConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	put(t, path, "# mine\nsurveys: never # really\ndatasets:\n")
	for _, err := range []error{
		AddSource(dir, Source{Name: "public", URL: "/x"}), AddDataset(dir, "one", ""), AddDataset(dir, "two", "public"), RemoveDataset(dir, "one"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# mine", "surveys: never # really", "url: /x", "id: two"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
	if strings.Contains(string(data), "one") {
		t.Errorf("one is still there:\n%s", data)
	}
}

func TestLock(t *testing.T) {
	dir := t.TempDir()
	unlock, err := Lock(context.Background(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	waited := false
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := Lock(ctx, dir, func() { waited = true }); !errors.Is(err, context.DeadlineExceeded) || !waited {
		t.Errorf("second lock: %v, waited %v", err, waited)
	}
	unlock()
	again, err := Lock(context.Background(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	again()
}

func TestStateNeverGoesBack(t *testing.T) {
	dir := t.TempDir()
	s, err := ReadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, serial := range []int64{5, 3} {
		if err := s.Accept(dir, "public", "d", serial, false, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if s, err = ReadState(dir); err != nil || s.Datasets["public"]["d"].Serial != 5 {
		t.Errorf("%+v, %v", s, err)
	}
	put(t, filepath.Join(dir, "state.json"), "{")
	if _, err := ReadState(dir); err == nil {
		t.Error("a damaged state.json was taken as empty")
	}
}

func TestFetchRefusesPlainHTTPRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			io.WriteString(w, "fine")
			return
		}
		http.Redirect(w, r, "http://registry.example.com/x", http.StatusFound)
	}))
	defer srv.Close()
	f, err := Open(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if body, err := f.Fetch(context.Background(), "ok"); err != nil {
		t.Error(err)
	} else {
		body.Close()
	}
	if _, err := f.Fetch(context.Background(), "moved"); !errors.Is(err, ErrUnreachable) || !strings.Contains(err.Error(), "refused a redirect to plain http") {
		t.Errorf("got %v", err)
	}
}

func TestMisspelledConfigKey(t *testing.T) {
	for text, want := range map[string]string{
		"sources:\n  - { name: acme, url: /x, git_host: [git.acme.example] }\n": "git_host",
		"sources:\n  - { name: acme, url: /x, unsinged: true }\n":               "unsinged",
		"lock: true\n": "lock",
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "config.yaml"), text)
		if _, err := Load(dir, t.TempDir(), ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", text, err)
		}
	}
	dir := t.TempDir()
	put(t, filepath.Join(dir, "config.yaml"), "policy: x\nsurveys: ask\n")
	c, err := Load(dir, t.TempDir(), "")
	if err != nil || len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "policy") {
		t.Errorf("policy: %v %+v", err, c)
	}
	put(t, filepath.Join(dir, "config.yaml"), "")
	if _, err := Load(dir, t.TempDir(), ""); err != nil {
		t.Errorf("empty config: %v", err)
	}
}
