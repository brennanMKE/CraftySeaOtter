// Package builtin builds the built-in cards of spec sections 3.4 and 6.12 from
// vendor indexes: Go standard-library packages from a toolchain ([GoCards]) and
// Apple frameworks and types from Apple's documentation index, cross-checked
// against the installed SDKs ([AppleCards]). [Write] stores them as canonical
// JSON.
//
// Every fact comes from an index. A seed list ([Seed]) only chooses entries and
// adds keywords, guidance and, where the vendor's own sentence doesn't fit, a
// summary. A seed entry the index doesn't contain is refused.
package builtin

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// maxSummary is the longest summary a card takes from a vendor, in bytes. An
// entry with a longer one needs a summary in the seed list.
const maxSummary = 200

// IssueKind says what a run found.
type IssueKind string

const (
	// Refused means that no card was built or written.
	Refused IssueKind = "refused"
	// Mismatch means that two vendor indexes disagree. The card is still built.
	Mismatch IssueKind = "mismatch"
	// Corrected means that the card has the SDK's version instead of an earlier
	// one from the documentation index.
	Corrected IssueKind = "corrected"
	// Unseeded means that the index has an entry the seed list lacks, so its
	// card has no keywords.
	Unseeded IssueKind = "unseeded"
	// Unindexed means that an entry exists but the index gives no version for
	// it. A Go package then has no card; an Apple library has one without that
	// platform's version.
	Unindexed IssueKind = "unindexed"
	// Stale means that a card exists for an entry this run didn't build. It is
	// never deleted here: removal is a person's decision (spec section 6.7).
	Stale IssueKind = "stale"
)

// Issue is something a run found that a person may need to act on.
type Issue struct {
	Kind    IssueKind
	ID      string
	Message string
}

func (i Issue) String() string { return fmt.Sprintf("%s %s: %s", i.Kind, i.ID, i.Message) }

// WriteResult counts what Write did.
type WriteResult struct {
	Written, Unchanged int
	Bytes              int // total canonical size of the cards passed in
}

// Write stores cards below dir, one canonical JSON file each, at the path given
// by [Path]. It sets source_index.observed_at: now for a new card or one whose
// facts changed, and the stored value otherwise. A run that finds nothing new
// therefore writes nothing. Keywords and guidance are not facts, so a change to
// them keeps the stored time.
//
// A card that fails validation is refused, and its stored version is kept.
func Write(dir string, cards []*card.Card, now time.Time) (WriteResult, []Issue, error) {
	var res WriteResult
	var issues []Issue
	built := map[string]bool{}
	roots := map[string]bool{}
	for _, c := range cards {
		p, err := Path(c.PackageID)
		if err != nil {
			return res, issues, err
		}
		if built[p] {
			return res, issues, fmt.Errorf("builtin: %s is built twice", c.PackageID)
		}
		built[p] = true
		parts := strings.SplitN(p, "/", 3)
		roots[parts[0]+"/"+parts[1]] = true

		file := filepath.Join(dir, filepath.FromSlash(p))
		old, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return res, issues, err
		}
		observed := now.UTC().Format("2006-01-02T15:04:05Z")
		if old != nil {
			stored, err := card.Decode(old)
			if err != nil {
				return res, issues, fmt.Errorf("builtin: %s: %w", file, err)
			}
			same, err := sameFacts(stored, c)
			if err != nil {
				return res, issues, err
			}
			if same {
				observed = stored.SourceIndex.ObservedAt
			}
		}
		n := *c
		n.SourceIndex = &card.SourceIndex{Name: c.SourceIndex.Name, ObservedAt: observed}
		// The vocabulary is checked where the ledger is, not here.
		if ps := append(n.Validate(), n.Check(card.Policy{Keywords: n.Keywords})...); len(ps) > 0 {
			for _, p := range ps {
				issues = append(issues, Issue{Refused, n.PackageID, p.String()})
			}
			continue
		}
		b, err := n.Canonical()
		if err != nil {
			return res, issues, err
		}
		res.Bytes += len(b)
		if bytes.Equal(b, old) {
			res.Unchanged++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return res, issues, err
		}
		if err := os.WriteFile(file, b, 0o644); err != nil {
			return res, issues, err
		}
		res.Written++
	}

	for root := range roots {
		err := filepath.WalkDir(filepath.Join(dir, filepath.FromSlash(root)), func(file string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(dir, file)
			if err != nil {
				return err
			}
			if rel = filepath.ToSlash(rel); !built[rel] {
				issues = append(issues, Issue{Stale, rel, "no longer built from the index and seed list"})
			}
			return nil
		})
		if err != nil {
			return res, issues, err
		}
	}
	sortIssues(issues)
	return res, issues, nil
}

// Path returns the slash-separated path of a built-in card's file, such as
// stdlib/go/net/http.json.
func Path(id string) (string, error) {
	p, err := card.ParseID(id)
	if err != nil || p.Kind == card.KindPackage {
		return "", fmt.Errorf("builtin: %q is not the id of a built-in card", id)
	}
	return string(p.Kind) + "/" + p.Path + ".json", nil
}

// sameFacts compares everything the index says about two cards.
func sameFacts(a, b *card.Card) (bool, error) {
	facts := func(c *card.Card) ([]byte, error) {
		n := *c
		n.Keywords, n.Guidance = nil, nil
		if n.SourceIndex != nil {
			n.SourceIndex = &card.SourceIndex{Name: n.SourceIndex.Name}
		}
		return n.Canonical()
	}
	x, err := facts(a)
	if err != nil {
		return false, err
	}
	y, err := facts(b)
	return bytes.Equal(x, y), err
}

func sortIssues(issues []Issue) {
	slices.SortStableFunc(issues, func(a, b Issue) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Message, b.Message))
	})
}

// summary picks the seed's summary or the vendor's sentence.
func summary(e Entry, vendor string) (string, error) {
	if e.Summary != "" {
		return e.Summary, nil
	}
	s := strings.Join(strings.Fields(vendor), " ")
	switch {
	case s == "":
		return "", errors.New("the index has no summary; add one to the seed list")
	case len(s) > maxSummary:
		return "", fmt.Errorf("the index's summary is %d bytes, more than %d; add one to the seed list", len(s), maxSummary)
	}
	return s, nil
}
