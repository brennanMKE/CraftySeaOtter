package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
)

const verifyHelp = `Asks the package's repo, with "git ls-remote" and your own git credentials, which
commit the card's release tag points to, and compares it with the card.

Exit code 0 means they match, and "show" then says so. Exit code 6 means the tag
is gone or points to another commit: don't install the package, and tell the
person. Exit code 5 means the repo couldn't be reached. A company's card that is not
under the git_hosts in the config for its source is refused with exit code 6, and
its repo is not contacted.

The check uses https and never asks for a password. If your git reaches a company's
host over ssh, tell git so once, and verify uses ssh for that company's packages:

  git config --global url."ssh://git@git.example.com/".insteadOf https://git.example.com/

ssh must work without questions: with a key in an agent, and a host key that is
already known.
`

const verifyTimeout = 30 * time.Second

// verified is verified.json: the last comparison of each package's release with
// its repo.
type verified map[string]verification

type verification struct {
	Repo   string    `json:"repo"`
	Tag    string    `json:"tag"`
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	// Mismatch is true if the repo's tag was gone or pointed to another commit.
	Mismatch bool `json:"mismatch,omitempty"`
}

func verifiedPath(dir string) string { return filepath.Join(dir, "verified.json") }

func readVerified(dir string) verified {
	v := verified{}
	if data, err := os.ReadFile(verifiedPath(dir)); err == nil && json.Unmarshal(data, &v) != nil {
		return verified{} // it is only a record of past checks
	}
	return v
}

// of returns the comparison of exactly this release, or nil.
func (v verified) of(c *card.Card) *verification {
	r := v[c.PackageID]
	if c.Release == nil || r.Commit == "" || r.Repo != c.Repo || r.Tag != c.Release.Tag || r.Commit != c.Release.Commit {
		return nil
	}
	return &r
}

func (a *app) verify(args []string) error {
	r, c, err := a.lookup("verify", args)
	if err != nil {
		return err
	}
	if c.BuiltIn() || c.Release == nil {
		return usageError("%s has no release to verify; it is not a package from a repo", r.PackageID)
	}
	if _, refused, err := a.sourceNow(r, c); err != nil {
		return err
	} else if refused != nil {
		return &cliError{exit: exitRefused, code: "git_host", message: sprintf("%s was not checked, and its repo was not contacted: %s; don't install it", r.PackageID, refused)}
	}
	ctx, stop := netContext()
	defer stop()
	dir, err := a.homeDir()
	if err != nil {
		return err
	}
	commit, err := remoteTag(ctx, dir, c.Repo, c.Release.Tag, r.Company != "")
	var bad *cliError
	if err == nil && commit != c.Release.Commit {
		found := "the repo has no such tag"
		if commit != "" {
			found = "the repo's tag points to " + commit
		}
		bad = &cliError{exit: exitRefused, code: "mismatch", message: sprintf("%s does not match its repo: the card says commit %s, but %s; don't install it", r.PackageID, shownCommit(c.Release.Commit), found)}
	} else if err != nil {
		return err
	}
	if err := a.recordVerified(ctx, dir, c, bad == nil); err != nil {
		return err
	}
	if bad != nil {
		return bad
	}
	if a.json {
		return a.printJSON(map[string]string{"package_id": r.PackageID, "result": "match", "tag": c.Release.Tag, "commit": commit})
	}
	a.printf("%s: %s. The card's release tag points to commit %s in its repo.\n", a.style(styleCyan, r.PackageID), a.style(styleGreen, "match"), commit)
	return nil
}

// sourceNow returns the source that a company's card belongs to by the config as it is
// now, which can be stricter than when the index was built. refused says why the card
// may not be used. Both are nil for a card that isn't a company's.
func (a *app) sourceNow(r *index.Row, c *card.Card) (src *home.Source, refused, err error) {
	if r.Company == "" {
		return nil, nil, nil
	}
	_, cfg, err := a.config()
	if err != nil {
		return nil, nil, err
	}
	if src = cfg.Supplier(r.Company); src == nil {
		return nil, errors.New("no source in the config has the prefix " + r.Company), nil
	}
	return src, src.CheckCard(c), nil
}

func (a *app) recordVerified(ctx context.Context, dir string, c *card.Card, ok bool) error {
	unlock, err := a.lock(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	v := readVerified(dir)
	v[c.PackageID] = verification{c.Repo, c.Release.Tag, c.Release.Commit, time.Now().UTC().Truncate(time.Second), !ok}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return home.WriteFile(verifiedPath(dir), append(data, '\n'))
}

var (
	commitRE  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	gitTagRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+/-]*$`)
	repoURLRE = regexp.MustCompile(`^https://[A-Za-z0-9][A-Za-z0-9.-]*(:[0-9]+)?(/[A-Za-z0-9._~-]+)+/?$`)
)

func shownCommit(s string) string {
	if commitRE.MatchString(s) {
		return s
	}
	return "(not a commit hash)"
}

// remoteTag asks a repo which commit a tag points to, through annotated tags. It
// returns "" if the tag doesn't exist.
//
// The URL and the tag come from a card, so git must not read them as anything
// else: both are matched against a strict pattern, neither can start with a
// hyphen or hold a wildcard, and "--" ends the options.
//
// Git may use only https. For a company's card (private) it may also use ssh, which
// happens only when the user's own git config rewrites the URL: a card can't name
// an ssh URL.
func remoteTag(ctx context.Context, dir, repo, tag string, private bool) (string, error) {
	u, err := url.Parse(repo)
	if err != nil || !repoURLRE.MatchString(repo) || slices.ContainsFunc(strings.Split(u.Path, "/"), func(s string) bool { return s == "." || s == ".." }) {
		return "", &cliError{exit: exitRefused, code: "bad_repo", message: "the card's repo is not a plain https URL, so it was not contacted"}
	}
	if !gitTagRE.MatchString(tag) || len(tag) > 200 {
		return "", &cliError{exit: exitRefused, code: "bad_tag", message: "the card's release tag has unusual characters, so the repo was not contacted"}
	}
	ref := "refs/tags/" + tag
	ctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	protocols := "https"
	if private {
		protocols = "https:ssh"
	}
	git := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir // not the project's directory, whose git config isn't the user's
		// The card chose the host, so git may use a login it has but not ask for one:
		// an empty GIT_ASKPASS turns off every askpass program, also a configured one.
		cmd.Env = append(cleanGitEnv(os.Environ()), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "GCM_INTERACTIVE=never",
			"GIT_ALLOW_PROTOCOL="+protocols, "GIT_SSH_COMMAND="+sshCommand, "GIT_SSH_VARIANT=ssh", "LC_ALL=C")
		cmd.WaitDelay = time.Second
		return cmd
	}
	var options []string
	if !private {
		// Many people send all of a forge's URLs over ssh. A public repo needs no
		// login, so ask it over https. The longest insteadOf wins in git.
		if to, err := git("ls-remote", "--get-url", "--", repo).Output(); err == nil && !strings.HasPrefix(string(to), "https://") {
			options = []string{"-c", "url." + repo + ".insteadOf=" + repo}
		}
	}
	cmd := git(append(options, "ls-remote", "--", repo, ref, ref+"^{}")...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); errors.Is(err, exec.ErrNotFound) {
		return "", &cliError{exit: exitFailure, code: "no_git", message: "git is not installed"}
	} else if err != nil {
		reason := "it did not answer in time"
		if ctx.Err() == nil {
			reason = gitReason(errOut.String())
		}
		return "", &cliError{exit: exitUnreachable, code: "unreachable", message: "the repo can't be read: " + reason}
	}
	var direct, peeled string
	for line := range strings.Lines(out.String()) {
		hash, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if !commitRE.MatchString(hash) {
			continue
		}
		switch name {
		case ref:
			direct = hash
		case ref + "^{}":
			peeled = hash
		}
	}
	if peeled != "" { // an annotated tag: the commit is behind it
		return peeled, nil
	}
	return direct, nil
}

// sshCommand replaces the user's choice of ssh program and its options, but not
// ~/.ssh/config. It can't ask for a password, a passphrase or a new host key.
const sshCommand = "ssh -oBatchMode=yes -oStrictHostKeyChecking=yes -oNumberOfPasswordPrompts=0 -oConnectTimeout=15 -oForwardAgent=no -oForwardX11=no -oClearAllForwardings=yes -oPermitLocalCommand=no"

var httpStatusRE = regexp.MustCompile(`returned error: ([1-5][0-9][0-9])\b`)

// gitReason describes a failure of git in our own words. What git prints can
// quote the server, which the card chose.
func gitReason(stderr string) string {
	if m := httpStatusRE.FindStringSubmatch(stderr); m != nil {
		return "it answered with HTTP status " + m[1]
	}
	for _, r := range []struct{ text, reason string }{
		{"Could not resolve host", "its host name can't be resolved"},
		{"Failed to connect", "it can't be connected to"},
		{"certificate", "its TLS certificate is not valid"},
		{"Host key verification failed", "ssh doesn't know its host key; connect to it once by hand"},
		{"Permission denied", "ssh was not allowed in; it needs a key that works without questions"},
		{"' not allowed", "git's config sends it to a transport that verify doesn't use"},
		{"Authentication failed", "it needs a login that git doesn't have"},
		{"could not read Username", "it needs a login that git doesn't have"},
		{"could not read Password", "it needs a login that git doesn't have"},
		{"not found", "it does not exist, or needs a login"},
	} {
		if strings.Contains(stderr, r.text) {
			return r.reason
		}
	}
	return "git ls-remote failed"
}

// cleanGitEnv drops the variables that point git at a repository, which a hook
// or a script may have set.
func cleanGitEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_TERMINAL_PROMPT", "GIT_ASKPASS", "GCM_INTERACTIVE", "GIT_ALLOW_PROTOCOL", "LC_ALL",
			"GIT_SSH", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT", "SSH_ASKPASS_REQUIRE":
		default:
			out = append(out, kv)
		}
	}
	return out
}

// releaseCheck says for show whether the release was compared with the repo, and
// with what result. at is nil unless they matched.
func (a *app) releaseCheck(r *index.Row, c *card.Card) (at *time.Time, mismatch bool, text string) {
	if dir, err := a.homeDir(); err == nil {
		if v := readVerified(dir).of(c); v != nil && v.Mismatch {
			return nil, true, "The release did not match its repo on " + v.At.Format(time.DateOnly) + ". Don't install it, and tell the person."
		} else if v != nil {
			return &v.At, false, "The release matched the repo on " + v.At.Format(time.DateOnly) + "."
		}
	}
	return nil, false, sprintf("The release was not compared with the repo; `%s verify %s` does that.", a.name, r.PackageID)
}
