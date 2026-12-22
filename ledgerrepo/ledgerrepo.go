// Package ledgerrepo writes package cards into the ledger, a git repo that holds
// every card's history (docs/registry-spec.md section 4.1). It works on a local
// working tree and never contacts a remote.
//
// A card is two files, committed together:
//
//	cards/<owner>/<name>.md     the rendering people and agents read
//	cards/<owner>/<name>.json   the canonical form, whose SHA-256 is the card's hash
package ledgerrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// Repo is a ledger in a local git working tree.
type Repo struct{ dir string }

// Open opens the ledger at dir, which must exist and be, or be inside, a git
// working tree. The cards directory is made directly below dir.
func Open(ctx context.Context, dir string) (*Repo, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	r := &Repo{abs}
	out, err := r.git(ctx, "", "rev-parse", "--is-inside-work-tree")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) != "true" {
		return nil, fmt.Errorf("ledger: %s is not in a git working tree", abs)
	}
	return r, nil
}

// Change is one change to one card.
type Change struct {
	Card *card.Card
	// Source names what made the change, such as "ingestion" or an evaluator key.
	// It is one line, and required.
	Source string
	// PreviousID is the card's old id if the package was renamed. Its files are
	// removed in the same commit. It has no effect if the ledger has no such card.
	PreviousID string
	// NoCommit writes the files and leaves the commit to the caller.
	NoCommit bool
}

// Outcome says what Add did.
type Outcome struct {
	Changed bool     // false if the ledger already held this card
	Commit  string   // the new commit, or "" if there is none
	Message string   // the commit message, also with NoCommit
	Files   []string // the card's files, relative to the ledger, with slashes
}

// Add writes a card and commits it, and nothing else, in one commit. If HEAD
// already holds the same card it does nothing. Other changes in the working tree
// or the index stay as they are. If the card's own files have uncommitted
// changes, Add refuses rather than overwrite them. If git refuses the commit, the
// files are put back.
//
// Only public packages have a place in the ledger's layout. Built-in and private
// cards are refused.
func (r *Repo) Add(ctx context.Context, ch Change) (*Outcome, error) {
	c := ch.Card
	if ps := c.Validate(); len(ps) > 0 {
		return nil, fmt.Errorf("ledger: the card is not valid: %s", ps[0])
	}
	if ch.Source == "" || strings.ContainsFunc(ch.Source, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return nil, errors.New("ledger: a change needs a source, on one line")
	}
	base, err := cardPath(c.PackageID)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{} // nil means remove
	if files[base+".json"], err = c.Canonical(); err != nil {
		return nil, err
	}
	if files[base+".md"], err = c.Markdown(); err != nil {
		return nil, err
	}
	out := &Outcome{Files: []string{base + ".json", base + ".md"}}
	paths := out.Files
	oldBase := base
	if ch.PreviousID != "" && ch.PreviousID != c.PackageID {
		prev, err := cardPath(ch.PreviousID)
		if err != nil {
			return nil, err
		}
		oldHead, err := r.head(ctx, prev+".json")
		if err != nil {
			return nil, err
		}
		newHead, err := r.head(ctx, base+".json")
		if err != nil {
			return nil, err
		}
		if oldHead != nil && newHead != nil {
			return nil, fmt.Errorf("ledger: can't rename %s: %s already has a card", ch.PreviousID, c.PackageID)
		}
		if oldHead != nil {
			oldBase = prev
			files[prev+".json"], files[prev+".md"] = nil, nil
			paths = append(paths[:2:2], prev+".json", prev+".md")
		}
	}

	same := true
	for _, p := range paths {
		head, err := r.head(ctx, p)
		if err != nil {
			return nil, err
		}
		same = same && head != nil == (files[p] != nil) && bytes.Equal(head, files[p])
	}
	dirty, err := r.git(ctx, "", append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	if dirty != "" {
		return nil, fmt.Errorf("ledger: the files of %s have uncommitted changes", c.PackageID)
	}
	if same {
		return out, nil
	}

	var old *card.Card
	if data, err := r.head(ctx, oldBase+".json"); err != nil {
		return nil, err
	} else if data != nil {
		if old, err = card.DecodeKnown(data); err != nil {
			return nil, fmt.Errorf("ledger: %s.json: %w", oldBase, err)
		}
	}
	out.Changed = true
	if out.Message, err = message(old, c, ch.Source); err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	before, err := write(root, paths, files)
	if err != nil {
		if before != nil {
			_, undoErr := write(root, paths, before)
			err = errors.Join(err, undoErr)
		}
		return nil, err
	}
	if ch.NoCommit {
		return out, nil
	}
	if out.Commit, err = r.commit(ctx, paths, out.Message); err != nil {
		// The context may be what failed, so undo without it.
		undo := context.WithoutCancel(ctx)
		_, resetErr := r.git(undo, "", append([]string{"reset", "-q", "--"}, paths...)...)
		_, writeErr := write(root, paths, before)
		return nil, errors.Join(err, resetErr, writeErr)
	}
	return out, nil
}

// Write writes a card's two files below dir without git, over whatever is there,
// and reports whether they changed. A job that adds many cards uses it and leaves
// one commit to the operator.
func Write(dir string, c *card.Card) (bool, error) {
	if ps := c.Validate(); len(ps) > 0 {
		return false, fmt.Errorf("ledger: the card is not valid: %s", ps[0])
	}
	base, err := cardPath(c.PackageID)
	if err != nil {
		return false, err
	}
	files := map[string][]byte{}
	if files[base+".json"], err = c.Canonical(); err != nil {
		return false, err
	}
	if files[base+".md"], err = c.Markdown(); err != nil {
		return false, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	before, err := write(root, []string{base + ".json", base + ".md"}, files)
	if err != nil {
		return false, err
	}
	for p, data := range files {
		if before[p] == nil || !bytes.Equal(before[p], data) {
			return true, nil
		}
	}
	return false, nil
}

// Path returns where a public package's canonical card is, relative to the
// ledger, with slashes.
func Path(id string) (string, error) {
	base, err := cardPath(id)
	return base + ".json", err
}

// GuidancePath returns where the reviewed guidance for a public package is,
// relative to the ledger, with slashes.
func GuidancePath(id string) (string, error) {
	base, err := cardPath(id)
	return "guidance/" + strings.TrimPrefix(base, "cards/") + ".yaml", err
}

// cardPath returns the ledger path of a public package's card, without its
// extension. ParseID allows no separator, "..", or leading slash in a segment.
func cardPath(id string) (string, error) {
	p, err := card.ParseID(id)
	if err != nil {
		return "", fmt.Errorf("ledger: %w", err)
	}
	if p.Kind != card.KindPackage || p.Company != "" {
		return "", fmt.Errorf("ledger: %s is not a public package", id)
	}
	return "cards/" + p.Path, nil
}

// message follows spec section 4.1: "portiko: v1.4.2 -> v1.5.0 (<commit>)".
func message(old, c *card.Card, source string) (string, error) {
	hash, err := c.Hash()
	if err != nil {
		return "", err
	}
	_, name, _ := strings.Cut(c.PackageID, "/")
	at := fmt.Sprintf("%s (%s)", c.Release.Tag, c.Release.Commit)
	var what string
	switch {
	case old == nil:
		what = "add at " + at
	case old.PackageID != c.PackageID:
		what = "rename from " + old.PackageID
	case old.Status != c.Status:
		what = fmt.Sprintf("%s -> %s", old.Status, c.Status)
	case old.Release == nil:
		what = "update at " + at
	case old.Release.Tag != c.Release.Tag:
		what = old.Release.Tag + " -> " + at
	default:
		what = "update at " + at
		o, n := *old, *c
		o.Guidance, n.Guidance = nil, nil
		oh, err1 := o.Hash()
		nh, err2 := n.Hash()
		if err1 == nil && err2 == nil && oh == nh {
			what = "update guidance at " + at
		}
	}
	return fmt.Sprintf("%s: %s\n\nCard: %s\nHash: %s\nSource: %s\n", name, what, c.PackageID, hash, source), nil
}

// write replaces the files and returns their former content, which is nil if
// nothing was written. A nil content means that the file is absent.
func write(root *os.Root, paths []string, files map[string][]byte) (map[string][]byte, error) {
	before := map[string][]byte{}
	for _, p := range paths {
		if err := checkDirs(root, p); err != nil {
			return nil, err
		}
		b, err := root.ReadFile(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && b == nil {
			b = []byte{}
		}
		before[p] = b
	}
	for _, p := range paths {
		if err := writeFile(root, p, files[p]); err != nil {
			return before, err
		}
	}
	return before, nil
}

func writeFile(root *os.Root, p string, data []byte) error {
	if data == nil {
		if err := root.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := root.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	// Write beside the file and rename, so a crash leaves no half card.
	tmp := p + ".tmp"
	if err := root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(tmp, p)
	}
	if err != nil {
		root.Remove(tmp)
	}
	return err
}

// checkDirs refuses symbolic links on the way to a card. os.Root keeps writes
// inside the ledger, but a link could still lead into its .git directory.
func checkDirs(root *os.Root, p string) error {
	parts := strings.Split(p, "/")
	for i := range parts {
		sub := strings.Join(parts[:i+1], "/")
		info, err := root.Lstat(sub)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		if last := i == len(parts)-1; last && !info.Mode().IsRegular() || !last && !info.IsDir() {
			return fmt.Errorf("ledger: %s is a link or has the wrong type", sub)
		}
	}
	return nil
}

func (r *Repo) commit(ctx context.Context, paths []string, msg string) (string, error) {
	if _, err := r.git(ctx, "", append([]string{"add", "--"}, paths...)...); err != nil {
		return "", err
	}
	args := append([]string{"commit", "--quiet", "--cleanup=verbatim", "--file=-", "--only", "--"}, paths...)
	if _, err := r.git(ctx, msg, args...); err != nil {
		return "", err
	}
	out, err := r.git(ctx, "", "rev-parse", "HEAD")
	return strings.TrimSpace(out), err
}

// head returns a file's content in HEAD, or nil if HEAD doesn't have it.
func (r *Repo) head(ctx context.Context, p string) ([]byte, error) {
	if _, err := r.git(ctx, "", "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return nil, ctx.Err() // no commits yet
	}
	list, err := r.git(ctx, "", "ls-tree", "--name-only", "HEAD", "--", p)
	if err != nil || list == "" {
		return nil, err
	}
	out, err := r.git(ctx, "", "cat-file", "blob", "HEAD:./"+p)
	return []byte(out), err
}

// git runs git in the ledger. Arguments never pass through a shell, and paths
// always follow "--" and are taken literally.
func (r *Repo) git(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.dir
	for _, e := range os.Environ() {
		// A caller that is itself a git hook has variables that name its own repo.
		switch k, _, _ := strings.Cut(e, "="); k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY",
			"GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_GLOB_PATHSPECS", "GIT_ICASE_PATHSPECS", "GIT_NOGLOB_PATHSPECS":
		default:
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_LITERAL_PATHSPECS=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ledger: git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
