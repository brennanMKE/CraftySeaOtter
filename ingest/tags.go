package ingest

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

const (
	// maxMisses is how many tags of one major version may fail before the rest of
	// that major is skipped, and maxChecked how many tags are read in all. They
	// bound the requests for a repo with many tags that can't be used.
	maxMisses  = 5
	maxChecked = 20
)

// Why a version tag can't be what a card describes.
const (
	whyRetracted  = "its go.mod or a later one retracts it"
	whyPrerelease = "its release is a draft or a pre-release"
	whyMoved      = "the Go module proxy has another commit for it, so the tag was moved"
)

// described is a release or a tag that a card can describe.
type described struct {
	Release
	published bool // it has a release, so there are notes
}

// tagRule judges the version tags of a repo whose package managers install from
// tags and don't read releases: one with a go.mod or a Package.swift in its root.
type tagRule struct {
	b    *Builder
	repo *Repo
	all  []Release
	// retracted has the retractions by module path, from the go.mod of the
	// module's highest version. Go reads them there too.
	retracted map[string][]versionRange
	refused   map[string]string // tag to why
}

// manifests reports whether files, the names in a repo's root, include a Go or a
// Swift manifest.
func manifests(files []string) (goMod, swift bool) {
	return slices.Contains(files, "go.mod"), slices.Contains(files, "Package.swift")
}

// installsFromTags reports whether the default branch has such a manifest in its
// root. A repo without one there may still hold modules in subdirectories; their
// tags have a prefix, or can't be told from the repo's own.
func (b *Builder) installsFromTags(ctx context.Context, repo *Repo) (bool, error) {
	files, err := b.Forge.RootFiles(ctx, repo.Owner, repo.Name, "")
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	goMod, swift := manifests(files)
	return goMod || swift, err
}

// release returns the tag's release, or nil.
func (r *tagRule) release(tag string) *Release {
	for i := range r.all {
		if r.all[i].Tag == tag {
			return &r.all[i]
		}
	}
	return nil
}

// pick returns the highest usable tag and up to n lower ones, highest first. The
// lower ones are only history, so their manifests are not read. It returns nothing
// if no tag is usable. Tags are stable versions, highest first; the retractions
// are right only if none is missing at the top.
func (r *tagRule) pick(ctx context.Context, tags []TagRef, n int, res *Result) ([]TagRef, error) {
	misses, checked := map[string]int{}, 0
	for i, t := range tags {
		v, _ := parseVersion(t.Name)
		if misses[v.num[0]] == maxMisses {
			continue
		}
		if checked++; checked > maxChecked {
			break
		}
		why, module, err := r.check(ctx, t)
		if err != nil {
			return nil, err
		}
		if why != "" {
			res.warn("tag %q was skipped: %s", t.Name, why)
			misses[v.num[0]]++
			continue
		}
		out, last := []TagRef{t}, v
		for _, old := range tags[i+1:] {
			if len(out) > n {
				break
			}
			w, _ := parseVersion(old.Name)
			if w.compare(last) == 0 || r.unreleased(old.Name) ||
				module != "" && (!isGoVersion(old.Name) || w.num[0] == v.num[0] && r.isRetracted(module, w)) {
				continue
			}
			out, last = append(out, old), w
		}
		return out, nil
	}
	return nil, nil
}

func (r *tagRule) unreleased(tag string) bool {
	rel := r.release(tag)
	return rel != nil && (rel.Draft || rel.Prerelease)
}

func (r *tagRule) isRetracted(module string, v version) bool {
	return slices.ContainsFunc(r.retracted[module], func(vr versionRange) bool { return vr.contains(v) })
}

// check says why a card can't describe a tag, or returns "" and, for a Go module,
// the module's path.
func (r *tagRule) check(ctx context.Context, t TagRef) (why, module string, err error) {
	why, module, err = r.judge(ctx, t)
	if why != "" {
		r.refused[t.Name] = why
	}
	return why, module, err
}

func (r *tagRule) judge(ctx context.Context, t TagRef) (why, module string, err error) {
	v, ok := parseVersion(t.Name)
	if !ok || !v.patch || v.pre != "" {
		return "it is not a full, stable version", "", nil
	}
	// The go command doesn't know about GitHub's drafts and pre-releases, so the
	// retractions in such a tag's go.mod count although the tag doesn't.
	unreleased := r.unreleased(t.Name)
	files, err := r.b.Forge.RootFiles(ctx, r.repo.Owner, r.repo.Name, t.Commit)
	if err != nil {
		return "", "", err
	}
	goMod, swift := manifests(files)
	switch {
	case goMod:
	case unreleased:
		return whyPrerelease, "", nil
	case swift:
		return "", "", nil
	default:
		return "it has no go.mod or Package.swift in its root", "", nil
	}
	data, err := r.b.Forge.File(ctx, r.repo.Owner, r.repo.Name, t.Commit, "go.mod")
	if errors.Is(err, ErrUnusable) {
		return "its go.mod can't be read", "", nil
	} else if err != nil {
		return "", "", err
	}
	module = goModulePath(string(data))
	base, fits := fitsMajor(module, v)
	switch {
	case !isGoVersion(t.Name):
		return "it is not a Go version", "", nil
	case !goPathRE.MatchString(module):
		return "its go.mod has no usable module path", "", nil
	case !fits:
		return "it does not fit the module path in its go.mod", "", nil
	}
	if _, ok := r.retracted[module]; !ok {
		r.retracted[module] = goRetractions(string(data))
	}
	if unreleased {
		return whyPrerelease, "", nil
	}
	if r.isRetracted(module, v) {
		return whyRetracted, "", nil
	}
	// The proxy keeps the first commit it saw for a version. A module that isn't
	// under the repo's own path gets the same check with its install command.
	if r.b.Modules != nil && strings.EqualFold(base, "github.com/"+r.repo.Owner+"/"+r.repo.Name) {
		commit, err := r.b.Modules.Commit(ctx, module, t.Name)
		switch {
		case errors.Is(err, ErrNoOrigin):
		case errors.Is(err, ErrNotFound):
			return "the Go module proxy does not have it", "", nil
		case err != nil:
			return "", "", err
		case commit != t.Commit:
			return whyMoved, "", nil
		}
	}
	return "", module, nil
}

// isGoVersion reports whether the go command takes a full version tag as it is.
func isGoVersion(tag string) bool {
	return strings.HasPrefix(tag, "v") && !strings.Contains(tag, "+")
}

// fitsMajor reports whether a module path has the suffix that a version's major
// number needs, and returns the path without a /vN suffix.
func fitsMajor(module string, v version) (base string, ok bool) {
	if m := gopkgRE.FindStringSubmatch(module); m != nil {
		return module, m[1] == v.num[0]
	}
	base, major := module, ""
	if m := goMajorRE.FindStringSubmatch(module); m != nil {
		base, major = strings.TrimSuffix(module, m[0]), m[1]
	}
	if v.num[0] == "0" || v.num[0] == "1" {
		return base, major == ""
	}
	return base, major == v.num[0]
}

// versionRange is a retraction: one version, or all from low to high.
type versionRange struct{ low, high version }

// contains is for stable versions only. A range that ends in a pre-release ends
// before the stable version of the same number.
func (r versionRange) contains(v version) bool {
	c := v.compare(r.high)
	return v.compare(r.low) >= 0 && (c < 0 || c == 0 && r.high.pre == "")
}

// goRetractions reads the retract directives of a go.mod. What doesn't parse is
// ignored; the go command would refuse such a file.
func goRetractions(mod string) []versionRange {
	out := []versionRange{}
	block := false
	for line := range strings.SplitSeq(mod, "\n") {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		if block && line == ")" {
			block = false
			continue
		}
		if !block {
			rest, ok := strings.CutPrefix(line, "retract")
			if !ok || rest == "" || !strings.ContainsAny(rest[:1], " \t([") {
				continue
			}
			if line = strings.TrimSpace(rest); line == "(" {
				block = true
				continue
			}
		}
		low, high := line, line
		if inner, ok := strings.CutPrefix(line, "["); ok {
			low, high, _ = strings.Cut(strings.TrimSuffix(inner, "]"), ",")
		}
		l, ok1 := parseVersion(strings.Trim(low, " \t\"`"))
		h, ok2 := parseVersion(strings.Trim(high, " \t\"`"))
		if ok1 && ok2 {
			out = append(out, versionRange{l, h})
		}
	}
	return out
}

// tagHistory fills in h by the rule for tags. It reports false if the repo's
// package managers don't install from tags, or none of its tags is usable.
func (b *Builder) tagHistory(ctx context.Context, h *history, stable []TagRef, complete bool, res *Result) (bool, error) {
	if len(stable) == 0 {
		return false, nil
	}
	ok, err := b.installsFromTags(ctx, h.repo)
	if !ok || err != nil {
		return false, err
	}
	rule := &tagRule{b: b, repo: h.repo, all: h.all, retracted: map[string][]versionRange{}, refused: map[string]string{}}
	h.refused = rule.refused
	if !complete {
		res.warn("the repo has more tags than were read; a higher version may be missing")
		// The highest release is known in any case.
		if rels := eligible(h.all); len(rels) > 0 {
			top, _ := parseVersion(stable[0].Name)
			if v, ok := parseVersion(rels[0].Tag); ok && v.patch && v.compare(top) > 0 {
				commit, err := b.commit(ctx, h, rels[0].Tag)
				if err != nil && !errors.Is(err, ErrNotFound) {
					return false, err
				} else if err == nil {
					stable = append([]TagRef{{rels[0].Tag, commit}}, stable...)
				}
			}
		}
	}
	// Of two spellings of one version, the one with a release comes first.
	slices.SortStableFunc(stable, func(x, y TagRef) int {
		v, _ := parseVersion(x.Name)
		w, _ := parseVersion(y.Name)
		if c := w.compare(v); c != 0 {
			return c
		}
		return btoi(rule.release(y.Name) != nil) - btoi(rule.release(x.Name) != nil)
	})
	tags, err := rule.pick(ctx, stable, maxHistory, res)
	if err != nil {
		return false, err
	}
	if len(tags) == 0 {
		res.warn("no version tag can be installed; the card follows the repo's releases")
		return false, nil
	}
	h.rule = rule
	h.rels, err = b.dated(ctx, h, tags)
	if err == nil && !h.rels[0].published {
		res.warn("tag %q has no GitHub release; its date comes from git and the card has no notes URL", h.rels[0].Tag)
	}
	return true, err
}

// dated looks up the date of each tag: its release's, or else git's, which costs a
// request or two.
func (b *Builder) dated(ctx context.Context, h *history, tags []TagRef) ([]described, error) {
	var out []described
	for _, t := range tags {
		h.commits[t.Name] = t.Commit
		i := slices.IndexFunc(h.all, func(r Release) bool { return r.Tag == t.Name && !r.Draft && !r.PublishedAt.IsZero() })
		if i >= 0 {
			out = append(out, described{h.all[i], true})
			continue
		}
		date, err := b.tagDate(ctx, h.repo, t.Name, t.Commit)
		if err != nil {
			return nil, err
		}
		out = append(out, described{Release: Release{Tag: t.Name, PublishedAt: date}})
	}
	return out, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// withdrawn reports whether the authors took a version back with a retraction.
func (h *history) withdrawn(tag string) bool {
	return h.rule != nil && h.rule.refused[tag] == whyRetracted
}

// tagTime is a tag's date from git: the annotated tag's, or else the commit's.
func (b *Builder) tagTime(ctx context.Context, repo *Repo, t *Tag) (time.Time, error) {
	if !t.Date.IsZero() {
		return t.Date, nil
	}
	return b.Forge.CommitDate(ctx, repo.Owner, repo.Name, t.Commit)
}
