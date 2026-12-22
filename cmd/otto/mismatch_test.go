package main

import (
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// verify compares the tag with the repo. A module path on another host may lead
// somewhere else (issue 0029).
func TestInstallFromAnotherHost(t *testing.T) {
	c := newCLI(t)
	install := map[string][]card.Install{
		"own":    {{Ecosystem: "go", Command: "go get github.com/h/own/v2/cmd@v1.5.0"}},
		"case":   {{Ecosystem: "go", Command: "go get GitHub.com/H/Case@v1.5.0"}},
		"swift":  {{Ecosystem: "swift", Command: "swift package add-dependency https://github.com/h/swift --from 1.5.0"}},
		"vanity": {{Ecosystem: "go", Command: "go install Go.Example.com/vanity/cmd/x@v1.5.0", Module: "go.example.com/vanity"}},
		"unused": {{Ecosystem: "go", Command: "go get github.com/h/unused@v1.5.0", Module: "go.example.com/unused"}},
		"forge":  {{Ecosystem: "go", Command: "go get gitlab.com/x/y@v1.5.0", Module: "gitlab.com/x/y"}},
		"near":   {{Ecosystem: "go", Command: "go get github.com.example.net/h/near@v1.5.0", Module: "github.com.example.net/h/near"}},
		"mixed": {{Ecosystem: "go", Command: "go get github.com/h/mixed@v1.5.0"}, {Ecosystem: "go", Command: "go get go.example.com/mixed", Module: "go.example.com/mixed"},
			{Ecosystem: "go", Command: "go install go.example.com/mixed/cmd@v1.5.0", Module: "go.example.com/mixed"}},
		"held": {{Ecosystem: "go", Command: "go get go.example.com/held@v9.9.9", Module: "go.example.com/held"}},
	}
	var cards []*card.Card
	for name, in := range install {
		p := indextest.Package("h/"+name, "s")
		p.Install = in
		cards = append(cards, p)
	}
	indextest.Write(t, c.home, "d", indextest.Dataset{Cards: cards})
	c.ok("index")
	for name, want := range map[string][]string{
		"own": {""}, "case": {""}, "swift": {""}, "unused": {""}, "vanity": {"go.example.com"}, "forge": {"gitlab.com"}, "near": {"github.com.example.net"},
		"mixed": {"", "go.example.com", "go.example.com"}, "held": nil,
	} {
		out := c.ok("show", "h/"+name)
		n := 0
		for _, h := range want {
			if h != "" {
				n = 1 // once for each host
				contains(t, out, "the command fetches from "+h+", not from the card's repo. `otto verify` did not check that host.")
			}
		}
		if got := strings.Count(out, "Not checked"); got != n {
			t.Errorf("%s: %d lines, want %d\n%s", name, got, n, out)
		}
		out = c.ok("show", "h/"+name, "--json")
		var got []string
		for _, in := range lines[showResult](t, out)[0].Install {
			got = append(got, in.UncheckedHost)
		}
		if !slices.Equal(got, want) || strings.Contains(out, "unchecked_host") != (n > 0) {
			t.Errorf("%s: %q, want %q\n%s", name, got, want, out)
		}
	}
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
