package ledgerrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

const (
	commit1 = "0123456789abcdef0123456789abcdef01234567"
	commit2 = "89abcdef0123456789abcdef0123456789abcdef"
)

func newCard(id, tag, commit string) *card.Card {
	return &card.Card{
		Schema: 1, PackageID: id, Name: "Portiko", Summary: "Sign-in.", Repo: "https://github.com/" + id, Status: card.StatusActive,
		Release: &card.Release{Tag: tag, Commit: commit, Date: "2026-12-01T00:00:00Z"},
	}
}

func isolateGit(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "Test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test@example.com")
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newRepo(t *testing.T) (*Repo, string) {
	t.Helper()
	isolateGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	r, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, dir
}

func add(t *testing.T, r *Repo, ch Change) *Outcome {
	t.Helper()
	if ch.Source == "" {
		ch.Source = "test"
	}
	out, err := r.Add(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHistory(t *testing.T) {
	r, dir := newRepo(t)
	c := newCard("kolonnade/portiko", "v1.4.2", commit1)
	first := add(t, r, Change{Card: c})
	if again := add(t, r, Change{Card: c}); again.Changed || again.Commit != "" {
		t.Errorf("unchanged card: %+v", again)
	}
	c.Guidance = &card.Guidance{UseWhen: []string{"x"}, Source: card.SourceMaintainer}
	add(t, r, Change{Card: c})
	c.Release.Previous = []card.PreviousRelease{{Tag: "v1.4.2", Commit: commit1, Date: c.Release.Date}}
	c.Release.Tag, c.Release.Commit = "v1.5.0", commit2
	add(t, r, Change{Card: c})
	c.License = "MIT"
	add(t, r, Change{Card: c})
	c.Status = card.StatusSuspended
	last := add(t, r, Change{Card: c, Source: "evaluator key 7"})

	want := strings.Join([]string{
		"portiko: active -> suspended",
		"portiko: update at v1.5.0 (" + commit2 + ")",
		"portiko: v1.4.2 -> v1.5.0 (" + commit2 + ")",
		"portiko: update guidance at v1.4.2 (" + commit1 + ")",
		"portiko: add at v1.4.2 (" + commit1 + ")",
	}, "\n")
	if got := git(t, dir, "log", "--format=%s", "--", "cards/kolonnade/portiko.md"); got != want {
		t.Errorf("history:\n%s\nwant:\n%s", got, want)
	}
	if got := git(t, dir, "rev-parse", "HEAD~4"); got != first.Commit {
		t.Errorf("first commit %s, want %s", first.Commit, got)
	}
	hash, _ := c.Hash()
	if body := git(t, dir, "log", "-1", "--format=%b"); body != "Card: kolonnade/portiko\nHash: "+hash+"\nSource: evaluator key 7" {
		t.Errorf("body %q", body)
	}
	data, err := os.ReadFile(filepath.Join(dir, last.Files[0]))
	if canon, _ := c.Canonical(); err != nil || string(data) != string(canon) {
		t.Errorf("JSON is not canonical: %v", err)
	}
	md, err := os.ReadFile(filepath.Join(dir, last.Files[1]))
	if want, _ := c.Markdown(); err != nil || string(md) != string(want) {
		t.Errorf("Markdown differs: %v", err)
	}
	if s := git(t, dir, "status", "--porcelain"); s != "" {
		t.Errorf("left over: %s", s)
	}
}

func TestLeavesOtherChangesAlone(t *testing.T) {
	_, top := newRepo(t)
	os.WriteFile(filepath.Join(top, "staged"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(top, "untracked"), []byte("x"), 0o644)
	git(t, top, "add", "staged")
	sub := filepath.Join(top, "ledger") // a ledger inside a larger repo
	os.Mkdir(sub, 0o755)
	t.Setenv("GIT_DIR", "/nonexistent") // as when called from a git hook
	r, err := Open(context.Background(), sub)
	if err != nil {
		t.Fatal(err)
	}
	add(t, r, Change{Card: newCard("acme/widget", "v1.0.0", commit1)})
	os.Unsetenv("GIT_DIR")
	if got := git(t, top, "show", "--name-only", "--format=", "HEAD"); got != "ledger/cards/acme/widget.json\nledger/cards/acme/widget.md" {
		t.Errorf("committed %q", got)
	}
	if got := git(t, top, "status", "--porcelain"); got != "A  staged\n?? untracked" {
		t.Errorf("status %q", got)
	}
	if out := add(t, r, Change{Card: newCard("acme/widget", "v1.0.0", commit1)}); out.Changed {
		t.Error("committed an unchanged card again")
	}
}

func TestNoCommitAndDirtyFiles(t *testing.T) {
	r, dir := newRepo(t)
	c := newCard("acme/widget", "v1.0.0", commit1)
	out := add(t, r, Change{Card: c, NoCommit: true})
	if !out.Changed || out.Commit != "" || out.Message == "" {
		t.Errorf("%+v", out)
	}
	if _, err := r.Add(context.Background(), Change{Card: c, Source: "test"}); err == nil {
		t.Error("overwrote uncommitted files")
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "x")
	if out := add(t, r, Change{Card: c}); out.Changed {
		t.Error("changed after a manual commit")
	}
}

func TestFailedCommitIsUndone(t *testing.T) {
	r, dir := newRepo(t)
	c := newCard("acme/widget", "v1.0.0", commit1)
	add(t, r, Change{Card: c})
	hook := filepath.Join(dir, ".git", "hooks", "pre-commit")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c.Release.Tag = "v1.1.0"
	for _, id := range []string{"acme/widget", "acme/new"} {
		c.PackageID = id
		if _, err := r.Add(context.Background(), Change{Card: c, Source: "test"}); err == nil {
			t.Fatal("the hook did not run")
		}
		if s := git(t, dir, "status", "--porcelain"); s != "" {
			t.Errorf("left over: %s", s)
		}
	}
	os.Remove(hook)
	if out := add(t, r, Change{Card: c}); out.Commit == "" {
		t.Error("the retry made no commit")
	}
}

func TestRename(t *testing.T) {
	r, dir := newRepo(t)
	add(t, r, Change{Card: newCard("acme/widget", "v1.0.0", commit1)})
	add(t, r, Change{Card: newCard("acme/taken", "v1.0.0", commit1)})
	if _, err := r.Add(context.Background(), Change{Card: newCard("acme/taken", "v1.0.0", commit1), PreviousID: "acme/widget", Source: "test"}); err == nil {
		t.Error("a rename replaced another card")
	}
	out := add(t, r, Change{Card: newCard("acme/gadget", "v1.0.0", commit1), PreviousID: "acme/widget"})
	if !strings.HasPrefix(out.Message, "gadget: rename from acme/widget\n") {
		t.Errorf("message %q", out.Message)
	}
	if got := git(t, dir, "ls-files"); got != "cards/acme/gadget.json\ncards/acme/gadget.md\ncards/acme/taken.json\ncards/acme/taken.md" {
		t.Errorf("files:\n%s", got)
	}
	// Repeating it is harmless.
	if out := add(t, r, Change{Card: newCard("acme/gadget", "v1.0.0", commit1), PreviousID: "acme/widget"}); out.Changed {
		t.Error("renamed twice")
	}
}

func TestHostileCards(t *testing.T) {
	r, dir := newRepo(t)
	ctx := context.Background()
	for _, id := range []string{
		"../../evil", "acme/..", "acme/../x", "/etc/passwd", "acme/a/b", "-c/x", "--help/x", "acme/a\nb", "acme/:(top)x",
		"platform:apple/cryptokit", "stdlib:go/net/http", "acme:git.example.com/x",
	} {
		if _, err := r.Add(ctx, Change{Card: newCard(id, "v1.0.0", commit1), Source: "test"}); err == nil {
			t.Errorf("accepted id %q", id)
		}
		if _, err := r.Add(ctx, Change{Card: newCard("acme/widget", "v1.0.0", commit1), PreviousID: id, Source: "test"}); err == nil {
			t.Errorf("accepted previous id %q", id)
		}
	}
	for _, src := range []string{"", "a\nHash: 0", "a\u202eb"} {
		if _, err := r.Add(ctx, Change{Card: newCard("acme/widget", "v1.0.0", commit1), Source: src}); err == nil {
			t.Errorf("accepted source %q", src)
		}
	}
	// Legal names that look like options, git's own files or comments.
	for _, id := range []string{"acme/-rf", "acme/--amend", "acme/.git", "acme/.gitattributes"} {
		if out := add(t, r, Change{Card: newCard(id, "#v1", commit1)}); out.Commit == "" {
			t.Errorf("%s: no commit", id)
		}
	}
	if got := git(t, dir, "rev-list", "--count", "HEAD"); got != "4" {
		t.Errorf("%s commits, want 4", got)
	}
	if got := git(t, dir, "log", "-1", "--format=%s"); got != ".gitattributes: add at #v1 ("+commit1+")" {
		t.Errorf("subject %q", got)
	}
}

func TestSymlinksAreRefused(t *testing.T) {
	outside := t.TempDir()
	c := newCard("acme/widget", "v1.0.0", commit1)
	for name, link := range map[string][2]string{
		"cards to the outside": {outside, "cards"},
		"cards to .git":        {".git", "cards"},
		"owner":                {"../.git", "cards/acme"},
		"file":                 {"../../.git/config", "cards/acme/widget.md"},
	} {
		t.Run(name, func(t *testing.T) {
			r, dir := newRepo(t)
			os.MkdirAll(filepath.Join(dir, filepath.Dir(link[1])), 0o755)
			if err := os.Symlink(link[0], filepath.Join(dir, link[1])); err != nil {
				t.Skip(err)
			}
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-qm", "link")
			if _, err := r.Add(context.Background(), Change{Card: c, Source: "test"}); err == nil {
				t.Error("followed the link")
			}
			if left, _ := os.ReadDir(outside); len(left) != 0 {
				t.Errorf("wrote outside: %v", left)
			}
			if _, err := os.Lstat(filepath.Join(dir, ".git", "acme")); err == nil {
				t.Error("wrote into .git")
			}
		})
	}
}

func TestOpenNeedsAWorkTree(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	if _, err := Open(context.Background(), dir); err == nil {
		t.Error("opened a plain directory")
	}
	if _, err := Open(context.Background(), filepath.Join(dir, "missing")); err == nil {
		t.Error("opened a missing directory")
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	c := newCard("acme/widget", "v1.0.0", commit1)
	for i, want := range []bool{true, false} {
		if changed, err := Write(dir, c); err != nil || changed != want {
			t.Errorf("write %d: %v, %v", i, changed, err)
		}
	}
	c.Release.Tag = "v1.1.0"
	if changed, err := Write(dir, c); err != nil || !changed {
		t.Errorf("new release: %v, %v", changed, err)
	}
	p, err := Path(c.PackageID)
	data, readErr := os.ReadFile(filepath.Join(dir, p))
	if canon, _ := c.Canonical(); err != nil || readErr != nil || string(data) != string(canon) {
		t.Errorf("%s: %v %v", p, err, readErr)
	}
	if _, err := Write(dir, newCard("../x", "v1.0.0", commit1)); err == nil {
		t.Error("accepted a hostile id")
	}
}
