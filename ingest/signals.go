package ingest

import (
	"context"
	"slices"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// Signals are a package's activity numbers (spec section 3.2). They change daily,
// so they are never part of a card. A field that is a nil pointer was not
// measured, which is not the same as zero.
type Signals struct {
	PackageID       string `json:"package_id"`
	Stars           int    `json:"stars"`
	Forks           int    `json:"forks"`
	OpenIssues      int    `json:"open_issues"` // without pull requests
	CreatedAt       string `json:"created_at"`  // dates are 2006-01-02
	PushedAt        string `json:"pushed_at"`
	LastReleaseDate string `json:"last_release_date,omitempty"`
	// Releases12m counts published releases, those of Go submodules included and
	// pre-releases not, or version tags if the repo publishes no releases. The
	// builder counts at most the releases Forge.Releases returns, and those of the
	// card's version tags that have no release; GitHub.Signals counts at most 100
	// releases, or 100 tags if there are none.
	Releases12m int `json:"releases_12m"`
	Commits90d  int `json:"commits_90d"`
	// The next three need sources the builder doesn't read yet: GraphQL, deps.dev
	// and the registry's own surveys.
	Contributors12m  *int   `json:"contributors_12m,omitempty"`
	DependentsPublic *int   `json:"dependents_public,omitempty"`
	ReportedUsers    *int   `json:"reported_users,omitempty"`
	Owner            string `json:"owner"`
	RepoNodeID       string `json:"repo_node_id"`
	Archived         bool   `json:"archived"`
	ObservedAt       string `json:"observed_at"`
}

// AtLeast raises the release date and count to what a card's release facts show. In
// a repo that publishes some releases, GitHub.Signals counts only those, but the
// card may describe a newer tag.
func (s *Signals) AtLeast(r *card.Release) {
	at, err := time.Parse(timeLayout, s.ObservedAt)
	if r == nil || err != nil {
		return
	}
	dates := []string{r.Date}
	for _, p := range r.Previous {
		dates = append(dates, p.Date)
	}
	n, yearAgo := 0, at.Truncate(24*time.Hour).AddDate(-1, 0, 0)
	for _, d := range dates {
		t, err := time.Parse(timeLayout, d)
		if err != nil {
			continue
		}
		s.LastReleaseDate = max(s.LastReleaseDate, t.Format(time.DateOnly))
		if t.After(yearAgo) {
			n++
		}
	}
	s.Releases12m = max(s.Releases12m, n)
}

func (b *Builder) signals(ctx context.Context, h *history, rel *card.Release) (*Signals, error) {
	repo := h.repo
	now := time.Now()
	if b.Now != nil {
		now = b.Now()
	}
	now = now.UTC()
	// Counting from midnight lets repeated runs on one day use the cache.
	today := now.Truncate(24 * time.Hour)
	commits, err := b.Forge.CommitsSince(ctx, repo.Owner, repo.Name, today.AddDate(0, 0, -90))
	if err != nil {
		return nil, err
	}
	pulls, err := b.Forge.OpenPulls(ctx, repo.Owner, repo.Name)
	if err != nil {
		return nil, err
	}
	s := &Signals{
		PackageID:  packageID(repo),
		Stars:      repo.Stars,
		Forks:      repo.Forks,
		OpenIssues: max(0, repo.OpenIssues-pulls),
		CreatedAt:  repo.CreatedAt.UTC().Format(time.DateOnly),
		PushedAt:   repo.PushedAt.UTC().Format(time.DateOnly),
		Commits90d: commits,
		Owner:      repo.Owner,
		RepoNodeID: repo.NodeID,
		Archived:   repo.Archived,
		ObservedAt: formatTime(now),
	}
	last, _ := time.Parse(timeLayout, rel.Date)
	list := slices.Clone(h.all)
	for _, r := range h.rels {
		if !r.published {
			list = append(list, r.Release)
		}
	}
	for _, r := range list {
		if r.Draft || r.Prerelease || isPrereleaseTag(r.Tag) {
			continue
		}
		if r.PublishedAt.After(today.AddDate(-1, 0, 0)) {
			s.Releases12m++
		}
		if r.PublishedAt.After(last) {
			last = r.PublishedAt
		}
	}
	if !last.IsZero() {
		s.LastReleaseDate = last.UTC().Format(time.DateOnly)
	}
	return s, nil
}
