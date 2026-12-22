package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/dataset"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

func TestInitGitHosts(t *testing.T) {
	company, c := newPublisher(t), newCLI(t)
	company.unsigned = true
	key := company.keyFile()
	for args, want := range map[string]string{
		"--prefix acme --unsigned":                                     "--unsigned needs --git-host <host>",
		"--prefix acme --unsigned --git-host github.com":               "anyone can have a repo on github.com",
		"--prefix acme --unsigned --git-host *.acme.example":           "must be a host name",
		"--prefix acme --unsigned --git-host https://git.acme.example": "must be a host name",
		"--prefix acme --git-host git.acme.example:8443 --key " + key:  "must be a host name",
		"--git-host git.acme.example --key " + key:                     "is for a company's source",
	} {
		if _, errOut, code := c.run(append([]string{"init", "--source", company.dir}, strings.Fields(args)...)...); code != 2 || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, %s", args, code, errOut)
		}
	}
	args := []string{"init", "--prefix", "acme", "--unsigned", "--source", company.dir, "--git-host", "github.com/Acme", "--git-host", "git.acme.example"}
	contains(t, c.ok(args...), "must be under: git.acme.example, github.com/acme.")
	contains(t, read(t, filepath.Join(c.home, "config.yaml")), "- git.acme.example\n", "- github.com/acme\n")
	contains(t, c.ok(append(args, "--json")...), `"git_hosts":["git.acme.example","github.com/acme"]`) // again
	if _, errOut, code := c.run(append(args, "--git-host", "git.example.net")...); code != 1 || !strings.Contains(errOut, "has other git hosts (git.acme.example, github.com/acme)") {
		t.Errorf("another list: exit %d, %s", code, errOut)
	}
	contains(t, c.ok("init", "--prefix", "beta", "--source", company.dir, "--key", key, "--git-host", "git.beta.example"), "must be under: git.beta.example.")
}

// Whoever can write to the bucket adds a card for a repo of their own, whose release
// really is the one on the card.
func TestGitHostsLimitAnUnsignedSource(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	url, first, _ := gitServer(t)
	server := strings.TrimSuffix(url, "acme/widget")
	global := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	write(t, global, "[url \""+server+"\"]\n\tinsteadOf = https://git.acme.example/\n\tinsteadOf = https://git.example.net/\n\tinsteadOf = https://github.com/\n")

	company, c := newPublisher(t), newCLI(t)
	company.unsigned = true
	pkg := func(id string) *card.Card {
		p := indextest.Package(id, "s")
		p.Release.Tag, p.Release.Commit = "light", first
		p.Install[0].Command = strings.TrimSuffix(p.Install[0].Command, "v1.5.0") + "light"
		return p
	}
	good, evil, forge := pkg("acme:git.acme.example/acme/widget"), pkg("acme:git.example.net/acme/widget"), pkg("acme:github.com/acme-evil/widget")
	evil.Release.Date = "2026-12-20T00:00:00Z"
	company.base("acme/platform", good, evil, forge)
	c.ok("init", "--prefix", "acme", "--unsigned", "--git-host", "git.acme.example", "--git-host", "github.com/acme", "--source", company.dir)
	c.ok("add", "acme/platform")

	// Neither the project nor the data can add a host.
	const wide = "git_hosts: [git.example.net]\nsources: [{ name: acme, url: /x, unsigned: true, git_hosts: [git.example.net] }]\n"
	for _, p := range []string{"config.yaml", ".otto/config.yaml", ".otto/modules.yaml"} {
		write(t, filepath.Join(c.dir, p), wide)
	}
	s := c.sync(4)
	write(t, filepath.Join(dataset.Path(c.home, "acme/platform"), "config.yaml"), wide)
	const reason = "its id or its repo is not under the git_hosts that the config lists for the source acme"
	if s.Index.Cards != 1 {
		t.Errorf("%+v", s)
	}
	out, _, code := c.run("index")
	if code != 4 {
		t.Errorf("index: exit %d", code)
	}
	contains(t, out, "Refused: "+evil.PackageID+" in acme/platform line 2: "+reason, "Refused: "+forge.PackageID)
	if got := c.find(); !slices.Equal(got, []string{good.PackageID}) {
		t.Errorf("find: %v", got)
	}
	for _, id := range []string{evil.PackageID, forge.PackageID} {
		if _, _, code := c.run("verify", id); code != 3 {
			t.Errorf("verify %s: exit %d", id, code)
		}
	}
	contains(t, c.ok("verify", good.PackageID), "match", first)
	contains(t, c.ok("show", good.PackageID), "The release matched the repo", "go get git.acme.example/acme/widget@light")

	// The config changes after the index was built. verify and show use the new list,
	// also against an earlier match, and lookups say that the index is out of date.
	path := filepath.Join(c.home, "config.yaml")
	old := read(t, path)
	for name, tc := range map[string]struct{ from, to, want string }{
		"another host": {"- git.acme.example", "- git.other.example", reason},
		"no list":      {"    git_hosts:\n      - git.acme.example\n      - github.com/acme\n", "", "the source acme is unsigned, so the config must say where the company's repos are"},
		"no source":    {"name: acme\n", "name: other\n", "no source in the config has the prefix acme"},
	} {
		text := strings.Replace(old, tc.from, tc.to, 1)
		if text == old {
			t.Fatalf("%s: the config doesn't have %q:\n%s", name, tc.from, old)
		}
		write(t, path, text)
		out, errOut, code := c.run("verify", good.PackageID)
		if code != 6 || out != "" || !strings.Contains(errOut, "its repo was not contacted: "+tc.want) {
			t.Errorf("%s: verify: exit %d, %s%s", name, code, out, errOut)
		}
		for _, args := range [][]string{{"show", good.PackageID}, {"show", good.PackageID, "--json"}} {
			out, errOut, code := c.run(args...)
			if code != 0 || strings.Contains(out, "go get") || strings.Contains(out, "matched the repo") || strings.Contains(out, `"release_verified_at":"`) || strings.Contains(out, "before you install it") {
				t.Errorf("%s: %v: exit %d\n%s", name, args, code, out)
			}
			contains(t, out, tc.want)
			contains(t, errOut, "changed after the index was built; run `otto index`")
		}
		if _, errOut, _ := c.run("find", "widget"); !strings.Contains(errOut, "changed after the index was built") {
			t.Errorf("%s: find: %s", name, errOut)
		}
	}
	// Without a list the source can't be used at all, and the error says what to add.
	write(t, path, strings.Replace(old, "    git_hosts:\n      - git.acme.example\n      - github.com/acme\n", "", 1))
	if s := c.sync(1); s.results() != "acme/platform failed" || !strings.Contains(s.Datasets[0].Message, "add `git_hosts: [<host>]` to it in config.yaml") || s.Index.Cards != 0 {
		t.Errorf("no list: %+v", s)
	}
	// Adding the host lets the card in; it is the person's decision.
	write(t, path, strings.Replace(old, "- git.acme.example", "- git.acme.example\n      - git.example.net", 1))
	c.sync(4)
	contains(t, c.ok("verify", evil.PackageID), "match")
}

func TestGitHostsLimitInstallCommands(t *testing.T) {
	for _, limited := range []bool{true, false} {
		company, c := newPublisher(t), newCLI(t)
		args := []string{"init", "--prefix", "acme", "--source", company.dir, "--key", company.keyFile()}
		if limited { // a signed source with the extra limit
			args = append(args, "--git-host", "git.acme.example", "--git-host", "go.acme.example/lib", "--git-host", "github.com/acme")
		}
		c.ok(args...)
		var cards []*card.Card
		want := map[string]string{}
		add := func(name, held, module, command string) {
			p := indextest.Package("acme:git.acme.example/t/"+name, "s")
			ecosystem, _, _ := strings.Cut(command, " ")
			p.Install = []card.Install{{Ecosystem: ecosystem, Command: command, Module: module}}
			cards, want[p.PackageID] = append(cards, p), held
		}
		add("own", "", "", "go get git.acme.example/t/own/v2@v1.5.0")
		add("swift", "", "", "swift package add-dependency https://git.acme.example/t/swift --from 1.5.0")
		add("vanity", "", "go.acme.example/lib/x", "go get go.acme.example/lib/x@v1.5.0")
		add("forge", "", "github.com/acme/x", "go get github.com/acme/x@v1.5.0")
		add("outside", "go.acme.example", "go.acme.example/libevil", "go get go.acme.example/libevil@v1.5.0")
		add("other", "github.com", "github.com/evil/x", "go get github.com/evil/x@v1.5.0")
		add("sub", "evil.git.acme.example", "evil.git.acme.example/x", "go install evil.git.acme.example/x/cmd@v1.5.0")
		add("suffix", "git.acme.example.example.net", "git.acme.example.example.net/x", "go get git.acme.example.example.net/x")
		add("unused", "go.example.net", "go.example.net/x", "go get git.acme.example/t/unused@v1.5.0")
		company.base("acme/platform", cards...)
		c.ok("add", "acme/platform")
		c.sync(0)
		for _, p := range cards {
			held := want[p.PackageID]
			out := c.ok("show", p.PackageID)
			if refused := limited && held != ""; refused == strings.Contains(out, p.Install[0].Command) || refused != strings.Contains(out, "it names a place on "+held+" that is not under the git_hosts in the config for the source acme") {
				t.Errorf("limited %v, %s:\n%s", limited, p.PackageID, out)
			}
			res := lines[showResult](t, c.ok("show", p.PackageID, "--json"))[0]
			if refused := limited && held != ""; len(res.InstallWithheld) == 1 != refused || len(res.Install) == 0 != refused {
				t.Errorf("limited %v, %s: %+v", limited, p.PackageID, res)
			}
		}
	}
	// A module path that isn't one is not repeated.
	in := card.Install{Ecosystem: "go", Command: "go get git.acme.example/x", Module: planted + "/x"}
	src := &home.Source{Name: "acme", Prefix: "acme", GitHosts: []string{"git.acme.example"}}
	if got := foreignHost(in, src); got != "another host" {
		t.Errorf("%q", got)
	}
}

func TestLockedGitHosts(t *testing.T) {
	company, c := newPublisher(t), newCLI(t)
	company.unsigned = true
	evil := indextest.Package("acme:git.example.net/x", "s")
	company.base("acme/platform", indextest.Package("acme:git.acme.example/x", "s"), evil)
	old := systemDir
	systemDir = t.TempDir()
	defer func() { systemDir = old }()
	write(t, filepath.Join(systemDir, "config.yaml"), "locked: true\nsources: [{ name: acme, url: "+company.dir+", unsigned: true, git_hosts: [git.acme.example] }]\ndatasets: [acme/platform]\n")
	write(t, filepath.Join(c.home, "config.yaml"), "sources: [{ name: acme, url: "+company.dir+", unsigned: true, git_hosts: [git.acme.example, git.example.net] }]\n")
	for _, env := range []string{"", "acme=" + company.dir} {
		t.Setenv("OTTO_SOURCES", env)
		out, errOut, code := c.inProcess("index")
		if env == "" {
			out, errOut, code = c.inProcess("sync")
		}
		if code != 4 || !strings.Contains(errOut, "the system config locks the source acme") {
			t.Errorf("exit %d\n%s%s", code, out, errOut)
		}
		contains(t, out, "Refused: "+evil.PackageID)
	}
	os.Unsetenv("OTTO_SOURCES")
	if _, errOut, code := c.inProcess("init", "--prefix", "acme", "--unsigned", "--source", company.dir, "--git-host", "git.example.net"); code != 1 || !strings.Contains(errOut, "has other git hosts (git.acme.example)") {
		t.Errorf("init: exit %d, %s", code, errOut)
	}
}
