package ingest

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ErrNoRelease means a repo has no release a card can describe.
var ErrNoRelease = errors.New("no release to describe")

var (
	versionRE   = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	submoduleRE = regexp.MustCompile(`/v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)([-+].*)?$`)
)

// version is a parsed release tag: v1.2.3, 1.2.3 or v1.2. The numbers stay
// strings, so that no size overflows.
type version struct {
	num   [3]string
	patch bool   // the tag has three numbers
	pre   string // the pre-release suffix, with its dash
}

func parseVersion(tag string) (version, bool) {
	m := versionRE.FindStringSubmatch(tag)
	if m == nil {
		return version{}, false
	}
	v := version{num: [3]string{m[1], m[2], m[3]}, patch: m[3] != "", pre: m[4]}
	if !v.patch {
		v.num[2] = "0"
	}
	return v, true
}

func (v version) compare(w version) int {
	for i := range v.num {
		if c := cmp.Or(cmp.Compare(len(v.num[i]), len(w.num[i])), strings.Compare(v.num[i], w.num[i])); c != 0 {
			return c
		}
	}
	return 0
}

func isPrereleaseTag(tag string) bool {
	v, ok := parseVersion(tag)
	return ok && v.pre != ""
}

func isSubmoduleTag(tag string) bool { return submoduleRE.MatchString(tag) }

// Newer reports whether release a is newer than b: by version if both tags are
// versions and the versions differ, otherwise by date (spec section 6.3).
// Neither may be a pre-release.
func Newer(aTag string, aDate time.Time, bTag string, bDate time.Time) bool {
	return compareReleases(aTag, aDate, bTag, bDate) > 0
}

func compareReleases(aTag string, aDate time.Time, bTag string, bDate time.Time) int {
	a, aok := parseVersion(aTag)
	b, bok := parseVersion(bTag)
	if aok && bok {
		if c := a.compare(b); c != 0 {
			return c
		}
	}
	return aDate.Compare(bDate)
}

// eligible returns the releases a card can describe, newest first. See the
// package comment for the rules.
func eligible(all []Release) []Release {
	var versions, others []Release
	for _, r := range all {
		if r.Draft || r.Prerelease || r.Tag == "" || r.PublishedAt.IsZero() || isSubmoduleTag(r.Tag) || isPrereleaseTag(r.Tag) {
			continue
		}
		if _, ok := parseVersion(r.Tag); ok {
			versions = append(versions, r)
		} else {
			others = append(others, r)
		}
	}
	rs := versions
	if len(rs) == 0 {
		rs = others
	}
	slices.SortStableFunc(rs, func(a, b Release) int {
		return cmp.Or(compareReleases(b.Tag, b.PublishedAt, a.Tag, a.PublishedAt), strings.Compare(a.Tag, b.Tag))
	})
	return rs
}

// stableTags returns the tags that are full, stable versions, highest first.
func stableTags(tags []TagRef) []TagRef {
	var out []TagRef
	for _, t := range tags {
		if v, ok := parseVersion(t.Name); ok && v.patch && v.pre == "" {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b TagRef) int {
		av, _ := parseVersion(a.Name)
		bv, _ := parseVersion(b.Name)
		return cmp.Or(bv.compare(av), strings.Compare(a.Name, b.Name))
	})
	return out
}
