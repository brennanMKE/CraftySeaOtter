package ingest

import (
	"context"
	"errors"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// StaleReport is what an agent claims: that it saw a release newer than the
// card's. It is a hint. Nothing in it reaches a card.
type StaleReport struct {
	ObservedTag    string
	ObservedCommit string // 40 lowercase hex digits
}

// ReleaseFacts is what the forge says about the release a report names.
type ReleaseFacts struct {
	Release
	Commit string // the commit the tag resolves to, or "" if there is no such tag
	// Unusable says why no card can describe the tag, in a repo whose package
	// managers install from tags.
	Unusable string
}

// StaleReason says why a stale report was accepted or discarded.
type StaleReason string

const (
	StaleAccepted       StaleReason = "accepted"
	StaleNoRelease      StaleReason = "release_not_found"
	StaleDraft          StaleReason = "release_is_draft"
	StalePrerelease     StaleReason = "release_is_prerelease"
	StaleSubmodule      StaleReason = "tag_is_for_a_submodule"
	StaleCommitMismatch StaleReason = "commit_mismatch"
	StaleRetagged       StaleReason = "release_retagged"
	StaleNotNewer       StaleReason = "not_newer"
	StaleNotInstallable StaleReason = "tag_not_installable"
)

// CountsAgainstSender reports whether a discard lowers the sender's reputation:
// the release does not exist or the commit does not match. A report that was
// late, or that names a release cards don't cover, does not (spec section 6.5).
func (r StaleReason) CountsAgainstSender() bool {
	return r == StaleNoRelease || r == StaleCommitMismatch
}

// VerifyStale decides a stale report from the card's current release and the
// forge's facts, which are nil if the forge has no such release. It has no other
// inputs and no side effects.
//
// StaleRetagged means that the report is true and names the card's own release,
// whose tag now points at another commit. It is discarded, and an operator
// should look at the package.
func VerifyStale(r StaleReport, current card.Release, facts *ReleaseFacts) StaleReason {
	switch {
	case facts == nil || facts.Tag != r.ObservedTag || r.ObservedTag == "":
		return StaleNoRelease
	case facts.Draft:
		return StaleDraft
	case facts.Commit == "" || facts.Commit != r.ObservedCommit:
		return StaleCommitMismatch
	case facts.Prerelease || isPrereleaseTag(facts.Tag):
		return StalePrerelease
	case isSubmoduleTag(facts.Tag):
		return StaleSubmodule
	case facts.Tag == current.Tag && facts.Commit != current.Commit:
		return StaleRetagged
	case facts.Tag == current.Tag:
		return StaleNotNewer
	case facts.Unusable != "":
		return StaleNotInstallable
	}
	// A date that doesn't parse is the zero time; the card's own is always valid.
	date, _ := time.Parse(time.RFC3339, current.Date)
	if !Newer(facts.Tag, facts.PublishedAt, current.Tag, date) {
		return StaleNotNewer
	}
	return StaleAccepted
}

// StaleFacts fetches what VerifyStale needs. It returns nil facts, and no error,
// if the release doesn't exist. A tag counts as one by the same rules as for a card:
// in a repo whose package managers install from tags, and in one that publishes no
// releases.
func (b *Builder) StaleFacts(ctx context.Context, owner, name, tag string) (*ReleaseFacts, error) {
	t, err := b.Forge.Tag(ctx, owner, name, tag)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	rel, err := b.Forge.ReleaseByTag(ctx, owner, name, tag)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if t == nil && rel == nil {
		return nil, nil
	}
	f := &ReleaseFacts{}
	if rel != nil {
		f.Release = *rel
	}
	if t == nil {
		return f, nil
	}
	f.Commit = t.Commit
	repo, err := b.repo(ctx, owner, name)
	if err != nil {
		return nil, err
	}
	h, err := b.history(ctx, repo, new(Result))
	if err != nil {
		return nil, err
	}
	if rel == nil {
		if h.rule == nil && !h.tagsOnly {
			return nil, nil
		}
		f.Tag = tag
		if f.PublishedAt, err = b.tagTime(ctx, repo, t); err != nil {
			return nil, err
		}
	}
	if h.rule != nil && !isPrereleaseTag(tag) && !isSubmoduleTag(tag) {
		if f.Unusable, _, err = h.rule.check(ctx, TagRef{tag, t.Commit}); err != nil {
			return nil, err
		}
	}
	return f, nil
}
