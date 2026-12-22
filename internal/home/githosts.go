package home

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// placeRE matches <host>[/<path>] in ASCII. It leaves no room for a scheme, a user,
// a port, a wildcard, an escape, an empty segment or a dot at the end of the host, so
// a match reads the same to every program.
var placeRE = regexp.MustCompile(`^[A-Za-z0-9]+(-+[A-Za-z0-9]+)*(\.[A-Za-z0-9]+(-+[A-Za-z0-9]+)*)*(/[A-Za-z0-9._~-]+)*$`)

// place returns the form of <host>[/<path>] that is compared: lowercase, as package
// ids are, and without .git at the end.
func place(s string) (string, bool) {
	if !placeRE.MatchString(s) {
		return "", false
	}
	segments := strings.Split(strings.TrimSuffix(strings.ToLower(s), ".git"), "/")
	if slices.ContainsFunc(segments[1:], func(p string) bool { return p == "" || p == "." || p == ".." }) {
		return "", false
	}
	return strings.Join(segments, "/"), true
}

// sharedHosts are hosts where anyone can get a repo or a module path, each with the
// form of a path that belongs to one owner. The list can't be complete.
var sharedHosts = map[string]string{
	"github.com": "acme", "gist.github.com": "acme", "gitlab.com": "acme", "bitbucket.org": "acme", "codeberg.org": "acme",
	"gitea.com": "acme", "gitee.com": "acme", "gitcode.com": "acme", "notabug.org": "acme", "framagit.org": "acme",
	"salsa.debian.org": "acme", "dev.azure.com": "acme", "huggingface.co": "acme", "hf.co": "acme", "tangled.org": "acme",
	"gopkg.in": "acme", "git.sr.ht": "~acme", "hg.sr.ht": "~acme", "launchpad.net": "~acme", "git.launchpad.net": "~acme",
	"sourceforge.net": "p/acme", "git.code.sf.net": "p/acme", "source.developers.google.com": "p/acme",
}

// ParseGitHosts checks the entries of a git_hosts list and returns them sorted, in
// the form that Source.GitHosts holds.
func ParseGitHosts(list []string) ([]string, error) {
	var out []string
	for _, s := range list {
		p, ok := place(strings.TrimSuffix(s, "/"))
		if !ok {
			return nil, fmt.Errorf("git host %q must be a host name, or a host and a path such as github.com/acme, without https://, a user, a port or a wildcard; write a name in another script in its xn-- form", s)
		}
		host, path, _ := strings.Cut(p, "/")
		example, shared := sharedHosts[strings.TrimPrefix(host, "www.")]
		if shared && (path == "" || strings.Count(path, "/") < strings.Count(example, "/")) {
			return nil, fmt.Errorf("git host %q: anyone can have a repo on %s, so this would not limit who a package comes from; add the company's own path, such as %[2]s/%s", s, host, example)
		}
		out = append(out, p)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// gitHosts reads the git_hosts setting. A setting without entries is an error, since
// it could mean no limit or nothing at all.
func gitHosts(n *yaml.Node) ([]string, error) {
	if n.IsZero() {
		return nil, nil
	}
	var list []string
	if err := n.Decode(&list); err != nil {
		return nil, errors.New("git_hosts must be a list, such as [git.acme.example]")
	}
	if len(list) == 0 {
		return nil, errors.New("git_hosts is empty; list the company's git hosts, or delete the setting")
	}
	return ParseGitHosts(list)
}

// AllowsPath reports whether <host>/<path>, such as a module path, is under one of
// the source's git hosts. Whole hosts and whole path segments must be equal. A source
// without a list allows everything if it is signed, and nothing if it isn't.
func (s *Source) AllowsPath(path string) bool {
	if len(s.GitHosts) == 0 {
		return !s.Unsigned
	}
	p, ok := place(path)
	return ok && slices.ContainsFunc(s.GitHosts, func(h string) bool { return p == h || strings.HasPrefix(p, h+"/") })
}

// AllowsRepo is AllowsPath for an https URL.
func (s *Source) AllowsRepo(repo string) bool {
	if len(s.GitHosts) == 0 {
		return !s.Unsigned
	}
	path, ok := strings.CutPrefix(repo, "https://")
	return ok && s.AllowsPath(strings.TrimSuffix(path, "/"))
}

// CheckCard returns an error if a company's card names a place, in its id or as its
// repo, that is not under the source's git hosts. The error holds only words from the
// config.
func (s *Source) CheckCard(c *card.Card) error {
	if err := s.needsGitHosts(); err != nil {
		return err
	}
	id, err := card.ParseID(c.PackageID)
	if err != nil || !s.AllowsPath(id.Path) || !s.AllowsRepo(c.Repo) {
		return fmt.Errorf("its id or its repo is not under the git_hosts that the config lists for the source %s", s.Name)
	}
	return nil
}

func (s *Source) needsGitHosts() error {
	if s.Unsigned && len(s.GitHosts) == 0 {
		return fmt.Errorf("the source %s is unsigned, so the config must say where the company's repos are; add `git_hosts: [<host>]` to it in config.yaml, such as [git.acme.example] or [github.com/acme]", s.Name)
	}
	return nil
}
