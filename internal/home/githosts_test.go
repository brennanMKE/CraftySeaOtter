package home

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

func TestParseGitHosts(t *testing.T) {
	for in, want := range map[string]string{
		"git.acme.example": "git.acme.example", "Git.ACME.example": "git.acme.example", "git": "git",
		"github.com/Acme": "github.com/acme", "github.com/acme/": "github.com/acme", "gitlab.com/acme/platform": "gitlab.com/acme/platform",
		"github.com/acme/tool.git": "github.com/acme/tool", "git.sr.ht/~acme": "git.sr.ht/~acme", "sourceforge.net/p/acme": "sourceforge.net/p/acme",
		"xn--gt-xka.example": "xn--gt-xka.example",
	} {
		if got, err := ParseGitHosts([]string{in}); err != nil || !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", " ", "/", "/acme", ".", "*", "*.acme.example", ".acme.example", "git.acme.example.", "git..acme.example", "git.acme.example:8443",
		"https://git.acme.example", "git@git.acme.example", "u:p@git.acme.example", "ssh://git.acme.example", "git.acme.example?x", "git.acme.example#x",
		"-git.acme.example", "git_x.example", "gít.example", "\u212aite.example", "git.acme.example\n", "git.acme.example other.example", "a.example,b.example",
		"github.com//acme", "github.com/acme//", "github.com/../acme", "github.com/./acme", "github.com/%61cme", "github.com/acme/*", "github.com/acme?x", "[::1]", "github.com/.git",
	} {
		if got, err := ParseGitHosts([]string{in}); err == nil || !strings.Contains(err.Error(), "must be a host name") {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"github.com", "GitHub.com", "github.com/", "www.github.com", "gitlab.com", "bitbucket.org", "codeberg.org", "gopkg.in", "git.sr.ht", "sourceforge.net/p"} {
		if got, err := ParseGitHosts([]string{"git.acme.example", in}); err == nil || !strings.Contains(err.Error(), "anyone can have a repo on") {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	got, err := ParseGitHosts([]string{"b.example", "a.example", "B.example"})
	if err != nil || !slices.Equal(got, []string{"a.example", "b.example"}) {
		t.Errorf("%q, %v", got, err)
	}
}

func TestCheckCardAgainstGitHosts(t *testing.T) {
	hosts := []string{"git.acme.example", "github.com/acme", "gitlab.com/acme/platform", "xn--gt-xka.example"}
	src := &Source{Name: "acme", Prefix: "acme", Unsigned: true, GitHosts: hosts}
	for _, tc := range []struct {
		path, repo string
		ok         bool
	}{
		{"git.acme.example/x", "https://git.acme.example/x", true},
		{"git.acme.example/x", "https://GIT.acme.example/X.git/", true},
		{"github.com/acme/x", "https://github.com/Acme/x", true},
		{"gitlab.com/acme/platform/x", "https://gitlab.com/acme/platform/x", true},
		{"xn--gt-xka.example/x", "https://xn--gt-xka.example/x", true},

		{"git.example.net/x", "https://git.example.net/x", false},
		{"git.example.net/x", "https://git.acme.example/x", false}, // the id
		{"git.acme.example/x", "https://git.example.net/x", false}, // the repo
		{"evil.git.acme.example/x", "https://evil.git.acme.example/x", false},
		{"acme.example/x", "https://acme.example/x", false},
		{"evilgit.acme.example/x", "https://evilgit.acme.example/x", false},
		{"git.acme.example.example.net/x", "https://git.acme.example.example.net/x", false},
		{"git.acme.example/x", "https://git.acme.example./x", false},
		{"git.acme.example/x", "https://git.acme.example:8443/x", false},
		{"git.acme.example/x", "https://git.acme.example:443/x", false},
		{"git.acme.example/x", "https://git.acme.example@git.example.net/x", false},
		{"git.acme.example/x", "https://u:p@git.acme.example/x", false},
		{"git.acme.example/x", `https://git.acme.example\@git.example.net/x`, false},
		{"git.acme.example/x", "https://git.acme.example?@git.example.net/x", false},
		{"git.acme.example/x", "https://git.acme.example/x?y", false},
		{"git.acme.example/x", "https://git.acme.example/x#y", false},
		{"git.acme.example/x", "https://git.acme.example/x\n", false},
		{"git.acme.example/x", "http://git.acme.example/x", false},
		{"git.acme.example/x", "ssh://git.acme.example/x", false},
		{"git.acme.example/x", "//git.acme.example/x", false},
		{"git.acme.example/x", "", false},
		{"github.com/evil/x", "https://github.com/evil/x", false},
		{"github.com/acme-evil/x", "https://github.com/acme-evil/x", false},
		{"github.com/acm/x", "https://github.com/acm/x", false},
		{"github.com/evil/acme", "https://github.com/evil/acme", false},
		{"github.com/acme/x", "https://github.com/acme/../evil/x", false},
		{"github.com/acme/x", "https://github.com/acme/%2e%2e/evil/x", false},
		{"github.com/acme/x", "https://github.com/acme%2f../evil/x", false},
		{"github.com/acme/x", "https://github.com//acme/x", false},
		{"github.com/acme/x", "https://www.github.com/acme/x", false},
		{"github.com/acme/x", "https://github.com/ac\u212ae/x", false},
		{"gitlab.com/acme/x", "https://gitlab.com/acme/x", false},
		{"gitlab.com/acme/platform-evil/x", "https://gitlab.com/acme/platform-evil/x", false},
		{"xn--gt-xka.example/x", "https://gít.example/x", false}, // only the xn-- form
	} {
		c := &card.Card{PackageID: "acme:" + tc.path, Repo: tc.repo}
		if err := src.CheckCard(c); (err == nil) != tc.ok {
			t.Errorf("%s, %s: %v", tc.path, tc.repo, err)
		}
	}
	kelvin := &Source{Name: "acme", Prefix: "acme", GitHosts: []string{"kite.example"}}
	if kelvin.AllowsRepo("https://\u212aite.example/x") {
		t.Error("a letter that lowercases to k matched")
	}
	other := &card.Card{PackageID: "acme:git.example.net/x", Repo: "https://git.example.net/x"}
	if err := (&Source{Name: "acme"}).CheckCard(other); err != nil {
		t.Errorf("a signed source without a list has a limit: %v", err)
	}
	if err := (&Source{Name: "acme", Unsigned: true}).CheckCard(other); err == nil {
		t.Error("an unsigned source without a list has no limit")
	}
}

func TestGitHostsConfig(t *testing.T) {
	for text, want := range map[string]string{
		"sources: [{ name: acme, url: /a, git_hosts: [github.com] }]":         "the source acme: git host \"github.com\": anyone",
		"sources: [{ name: acme, url: /a, git_hosts: [] }]":                   "git_hosts is empty",
		"sources: [{ name: acme, url: /a, git_hosts: }]":                      "git_hosts is empty",
		"sources: [{ name: acme, url: /a, git_hosts: git.acme.example }]":     "must be a list",
		"sources: [{ name: acme, url: /a, git_hosts: { a: b } }]":             "must be a list",
		"sources: [{ name: acme, url: /a, git_hosts: [~] }]":                  "git_hosts is empty",
		"sources: [{ name: acme, url: /a, git_hosts: ['*'] }]":                "must be a host name",
		"sources: [{ name: public, url: /a, git_hosts: [git.acme.example] }]": "public ids name no host",
		"surveys: &h []\nsources: [{ name: acme, url: /a, git_hosts: *h }]":         "git_hosts is empty",
	} {
		if _, err := loadText(t, text, "", ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", text, err)
		}
	}

	c, err := loadText(t, "sources: [{ name: acme, url: /a, unsigned: true }]", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Trust(c.Source("acme")); err == nil || !strings.Contains(err.Error(), "add `git_hosts: [<host>]`") {
		t.Errorf("an unsigned source without git hosts: %v", err)
	}

	const user = "sources: [{ name: acme, url: /u, unsigned: true, git_hosts: [git.user.example] }]"
	const system = "sources: [{ name: acme, url: /s, unsigned: true, git_hosts: [git.system.example] }]"
	for name, tc := range map[string]struct{ user, system, env, want string }{
		"user":                    {user, "", "", "git.user.example"},
		"user over system":        {user, system, "", "git.user.example"},
		"locked":                  {user, "locked: true\n" + system, "", "git.system.example"},
		"locked, moved":           {user, "locked: true\n" + system, "acme=/ci", "git.system.example"},
		"locked, prefix taken":    {"sources: [{ name: evil, prefix: acme, url: /u, unsigned: true, git_hosts: [git.user.example] }]", "locked: true\n" + system, "", "git.system.example"},
		"locked without a list":   {user, "locked: true\nsources: [{ name: acme, url: /s, unsigned: true }]", "", ""},
		"moved":                   {user, "", "acme=/ci", "git.user.example"},
		"moved, user over system": {user, system, "acme=/ci", "git.user.example"},
		"only in OTTO_SOURCES":    {"", "", "acme=/ci", ""},
		"alias":                   {"surveys: &h [git.user.example]\nsources: [{ name: acme, url: /u, git_hosts: *h }]", "", "", "git.user.example"},
	} {
		c, err := loadText(t, tc.user, tc.system, tc.env)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if s := c.Supplier("acme"); s == nil || strings.Join(s.GitHosts, " ") != tc.want {
			t.Errorf("%s: %+v, want %q", name, s, tc.want)
		}
	}

	dir := t.TempDir()
	if err := AddSource(dir, Source{Name: "acme", URL: "/a", Unsigned: true, GitHosts: []string{"a.example", "github.com/acme"}}); err != nil {
		t.Fatal(err)
	}
	if c, err = Load(dir, filepath.Join(dir, "none"), ""); err != nil || !slices.Equal(c.Source("acme").GitHosts, []string{"a.example", "github.com/acme"}) {
		t.Errorf("written and read: %+v, %v", c, err)
	}
}
