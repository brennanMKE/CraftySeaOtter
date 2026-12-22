package main

import (
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

// A repo's host is chosen by the card. It must neither make git ask the person
// for a password nor put its own words in the error.
func TestVerifyHostCannotPromptOrSpeak(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/a/login"):
			w.Header().Set("WWW-Authenticate", `Basic realm="`+planted+`"`)
			w.WriteHeader(http.StatusUnauthorized)
		case strings.HasPrefix(r.URL.Path, "/a/body"):
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, planted+"\n")
		default: // an error packet of the smart protocol
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
			io.WriteString(w, "001e# service=git-upload-pack\n0000001cERR "+planted)
		}
	}))
	defer srv.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	write(t, ca, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})))
	t.Setenv("GIT_SSL_CAINFO", ca)
	asked, ask := filepath.Join(t.TempDir(), "asked"), filepath.Join(t.TempDir(), "askpass")
	if err := os.WriteFile(ask, []byte("#!/bin/sh\ntouch '"+asked+"'\necho x\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_ASKPASS", ask)
	t.Setenv("SSH_ASKPASS", ask)

	c := newCLI(t)
	var cards []*card.Card
	for _, name := range []string{"login", "body", "packet"} {
		p := indextest.Package("a/"+name, "s")
		p.Repo = srv.URL + "/a/" + name
		cards = append(cards, p)
	}
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: cards})
	c.ok("index")
	for _, k := range cards {
		out, errOut, code := c.run("verify", k.PackageID)
		if code != 5 || strings.Contains(out+errOut, "PLANTED") {
			t.Errorf("%s: exit %d\n%s%s", k.PackageID, code, out, errOut)
		}
	}
	if _, err := os.Stat(asked); err == nil {
		t.Error("a card's repo made git ask for a password")
	}
}

func TestShowAfterMismatch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	url, first, second := gitServer(t)
	c := newCLI(t)
	p := indextest.Package("v/moved", "s")
	p.Repo, p.Release.Tag, p.Release.Commit = url, "moved", first
	p.Install = []card.Install{{Ecosystem: "go", Command: "go get go.example.com/moved@moved", Module: "go.example.com/moved"}}
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: []*card.Card{p}})
	c.ok("index")
	contains(t, c.ok("show", "v/moved"), "go get ")
	if _, _, code := c.run("verify", "v/moved"); code != 6 {
		t.Fatalf("verify: exit %d", code)
	}
	for _, args := range [][]string{{"show", "v/moved"}, {"show", "v/moved", "--json"}} {
		out := c.ok(args...)
		contains(t, out, "did not match its repo")
		if strings.Contains(out, "go get") || strings.Contains(out, "was not compared") {
			t.Errorf("%v after a mismatch:\n%s", args, out)
		}
	}
	// The record is about one release only, and a later match replaces it.
	p.Release.Commit = second
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: []*card.Card{p}})
	c.ok("index")
	contains(t, c.ok("show", "v/moved"), "go get ", "was not compared")
	c.ok("verify", "v/moved")
	contains(t, c.ok("show", "v/moved"), "go get ", "The release matched")
}

func TestInstallNamesTheRelease(t *testing.T) {
	c := newCLI(t)
	var cards []*card.Card
	for name, in := range map[string]card.Install{
		"go-commit": {Ecosystem: "go", Command: "go get github.com/b/go-commit@" + strings.Repeat("e", 40)},
		"go-branch": {Ecosystem: "go", Command: "go get github.com/b/go-branch@main"},
		"swift-new": {Ecosystem: "swift", Command: "swift package add-dependency https://github.com/b/swift-new --exact 9.9.9"},
		"host":      {Ecosystem: "go", Command: "go get github.com/x/y@v1.5.0", Module: "github.com/x/y"},
		"whole":     {Ecosystem: "go", Command: "go get github.com/x/y@v1.5.0", Module: "github.com"},
	} {
		p := indextest.Package("b/"+name, "s")
		p.Install = []card.Install{in}
		cards = append(cards, p)
	}
	good := indextest.Package("b/good", "s")
	good.Install = []card.Install{{Ecosystem: "go", Command: "go get github.com/b/good"}, {Ecosystem: "go", Command: "go get github.com/b/good@v1.5.0"},
		{Ecosystem: "swift", Command: "swift package add-dependency https://github.com/b/good --from 1.5.0"}}
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: append(cards, good)})
	c.ok("index")
	for _, p := range cards {
		out := c.ok("show", p.PackageID)
		if !strings.Contains(out, "Withheld an install command") || strings.Contains(out, p.Install[0].Command) {
			t.Errorf("%s:\n%s", p.PackageID, out)
		}
	}
	if out := c.ok("show", "b/good"); strings.Contains(out, "Withheld") {
		t.Errorf("a good command was withheld:\n%s", out)
	}
}
