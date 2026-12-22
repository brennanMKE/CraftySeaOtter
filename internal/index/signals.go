package index

import (
	"slices"
	"time"
)

// Signals are a package's activity facts from its forge (spec section 3.2). A
// nil field is unknown.
type Signals struct {
	Stars            *int64 `json:"stars,omitempty"`
	Forks            *int64 `json:"forks,omitempty"`
	OpenIssues       *int64 `json:"open_issues,omitempty"`
	CreatedAt        string `json:"created_at,omitempty"`
	PushedAt         string `json:"pushed_at,omitempty"`
	LastReleaseDate  string `json:"last_release_date,omitempty"`
	Releases12m      *int64 `json:"releases_12m,omitempty"`
	Commits90d       *int64 `json:"commits_90d,omitempty"`
	Contributors12m  *int64 `json:"contributors_12m,omitempty"`
	DependentsPublic *int64 `json:"dependents_public,omitempty"`
	ReportedUsers    *int64 `json:"reported_users,omitempty"`
	Archived         bool   `json:"archived,omitempty"`
	ObservedAt       string `json:"observed_at,omitempty"`
}

// Activities lists the activity labels in the order find ranks them. A package
// is unknown when there are no signals and its last release is old.
var Activities = []string{"active", "quiet", "unknown", "stale", "archived"}

// A package this widely used, ten times what a seed needs (spec section 6.4.1), is
// finished rather than abandoned while its last release is under 36 months old.
const (
	widelyUsedStars      = 10_000
	widelyUsedDependents = 1_000
)

func (s *Signals) widelyUsed() bool {
	return s.Stars != nil && *s.Stars >= widelyUsedStars ||
		s.DependentsPublic != nil && *s.DependentsPublic >= widelyUsedDependents
}

// activity applies the fixed rules of spec section 3.2. Ages are measured from
// the day the signals were observed, so the same files always give the same
// label, and packages don't look abandoned only because the last sync is old.
// now is used when there is no such day.
//
// The signals hold no date for the last commit, so the last push stands in for
// it. Without signals only the card's release date is known: it can show that a
// package is active or quiet, but not that it is stale.
func activity(s *Signals, releaseDate string, now time.Time) string {
	if s == nil {
		s = &Signals{}
	}
	if s.Archived {
		return "archived"
	}
	at, observed := parseDay(s.ObservedAt)
	if !observed {
		at = now
	}
	within := func(months int, dates ...string) bool {
		return slices.ContainsFunc(dates, func(d string) bool {
			t, ok := parseDay(d)
			return ok && !t.Before(at.AddDate(0, -months, 0))
		})
	}
	commits := int64(0)
	if s.Commits90d != nil {
		commits = *s.Commits90d
	}
	switch {
	case commits >= 10 || within(6, s.LastReleaseDate, releaseDate):
		return "active"
	case commits > 0 || within(18, s.LastReleaseDate, releaseDate, s.PushedAt):
		return "quiet"
	case s.widelyUsed() && within(36, s.LastReleaseDate, releaseDate):
		return "quiet"
	case !observed:
		return "unknown"
	}
	return "stale"
}

// parseDay reads a date or a UTC time.
func parseDay(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	t, err := time.Parse(time.DateOnly, s)
	return t, err == nil
}
