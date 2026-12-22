package card

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Problem is one reason a card is refused. It never quotes card text, except
// that Field can hold the start of an unusual map key, escaped to ASCII.
type Problem struct {
	Field   string // path such as release.commit, or "" for the whole card
	Message string
}

func (p Problem) String() string {
	if p.Field == "" {
		return p.Message
	}
	return p.Field + ": " + p.Message
}

type problems []Problem

func (ps *problems) add(field, format string, args ...any) {
	*ps = append(*ps, Problem{field, fmt.Sprintf(format, args...)})
}

const exampleField = "guidance.integration.minimal_example"

var (
	slugRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9_.+#-]*$`)
	commitRE  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	tagRE     = regexp.MustCompile(`^[^\s~^:?*\[\\]+$`)
	versionRE = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+~:_-]*$`)
)

// Validate checks a card against schema version 1 and returns every problem
// found, or nil. It needs nothing but the card. Check holds the content rules
// that also need a policy.
func (c *Card) Validate() []Problem {
	var ps problems
	require := func(field string, ok bool) {
		if !ok {
			ps.add(field, "is required")
		}
	}

	if c.Schema != SchemaVersion {
		ps.add("schema", "must be %d", SchemaVersion)
	}
	kind := c.Kind
	if kind == "" {
		kind = KindPackage
	}
	kindOK := oneOf(&ps, "kind", kind, KindPackage, KindPlatform, KindStdlib)
	id, idErr := ParseID(c.PackageID)
	if idErr != nil {
		ps.add("package_id", "%s", idErr)
	} else if kindOK && id.Kind != kind {
		ps.add("package_id", "is a %s id on a %s card", id.Kind, kind)
	}
	require("name", c.Name != "")
	require("summary", c.Summary != "" || c.Upstream != "") // a fork inherits it
	oneOf(&ps, "status", c.Status, StatusActive, StatusDeprecated, StatusSuspended, StatusYanked, StatusRemoved)

	if len(c.Keywords) > MaxKeywords {
		ps.add("keywords", "has %d entries, more than %d", len(c.Keywords), MaxKeywords)
	}
	slugs(&ps, "keywords", c.Keywords)
	if c.Tags != nil {
		slugs(&ps, "tags.lang", c.Tags.Lang)
		slugs(&ps, "tags.platform", c.Tags.Platform)
		slugs(&ps, "tags.runtime", c.Tags.Runtime)
	}
	cardIDs(&ps, "depends_on_cards", c.DependsOnCards)
	cardIDs(&ps, "pairs_with_cards", c.PairsWithCards)

	if g := c.Guidance; g != nil {
		if c.BuiltIn() {
			// A vendor proves no ownership and has no .otto/guidance.yaml.
			oneOf(&ps, "guidance.source", g.Source, SourceEvaluator)
		} else {
			oneOf(&ps, "guidance.source", g.Source, SourceRepo, SourceMaintainer, SourceEvaluator)
		}
	}

	if kindOK {
		c.forbidden(&ps, kind)
	}
	switch kind {
	case KindPackage:
		c.validatePackage(&ps, id)
	case KindPlatform, KindStdlib:
		c.validateBuiltIn(&ps, id)
	}

	validUTF8 := true
	walkStrings("", c.tree(), func(field, s string) {
		if !utf8.ValidString(s) {
			validUTF8 = false
			ps.add(field, "is not valid UTF-8")
			return
		}
		for _, r := range s {
			if (r == '\n' || r == '\t') && field == exampleField {
				continue
			}
			if r == utf8.RuneError || hidden(r) {
				ps.add(field, "contains the control, invisible or replacement character %U", r)
				return
			}
		}
	})
	if b, err := c.Canonical(); err != nil {
		if validUTF8 { // the bad string is a map key
			ps.add("", "a key is not valid UTF-8")
		}
	} else if len(b) > MaxSize {
		ps.add("", "canonical form is %d bytes, more than %d", len(b), MaxSize)
	}
	return ps
}

// forbidden reports fields that belong to the other kinds.
func (c *Card) forbidden(ps *problems, kind Kind) {
	fields := []struct {
		name    string
		set     bool
		builtIn bool // the field belongs to built-in cards
	}{
		{"repo", c.Repo != "", false},
		{"upstream", c.Upstream != "", false},
		{"stage", c.Stage != "", false},
		{"docs", c.Docs != nil, false},
		{"install", len(c.Install) > 0, false},
		{"release", c.Release != nil, false},
		{"maintainers", len(c.Maintainers) > 0, false},
		{"guidance.written_for_release", c.Guidance != nil && c.Guidance.WrittenForRelease != "", false},
		{"vendor", c.Vendor != "", true},
		{"docs_url", c.DocsURL != "", true},
		{"use", len(c.Use) > 0, true},
		{"availability", len(c.Availability) > 0, true},
		{"distro_packages", len(c.DistroPackages) > 0, true},
		{"source_index", c.SourceIndex != nil, true},
	}
	for _, f := range fields {
		if f.set && f.builtIn != (kind != KindPackage) {
			ps.add(f.name, "is not allowed on a %s card", kind)
		}
	}
}

func (c *Card) validatePackage(ps *problems, id ID) {
	if u, msg := parseHTTPS(c.Repo); msg != "" {
		ps.add("repo", "%s", msg)
	} else if strings.Trim(u.Path, "/") == "" || u.RawQuery != "" || u.Fragment != "" {
		ps.add("repo", "must be the URL of a repo, with a path and no query or fragment")
	}
	if c.Stage != "" {
		oneOf(ps, "stage", c.Stage, StageEstablished, StageIncubating)
	}
	if c.Upstream != "" {
		if up, err := ParseID(c.Upstream); err != nil || up.Kind != KindPackage || up.Company != "" {
			ps.add("upstream", "must be the id of a public package")
		}
		if id.Company == "" {
			ps.add("upstream", "is allowed only on a company's private card")
		}
	}
	if c.Docs != nil {
		repoPath(ps, "docs.readme", c.Docs.Readme)
		repoPath(ps, "docs.agents", c.Docs.Agents)
	}
	for i, in := range c.Install {
		f := fmt.Sprintf("install[%d]", i)
		if in.Module != "" && !modulePath.MatchString(in.Module) {
			ps.add(f+".module", "is not a module path")
		}
		if !slugRE.MatchString(in.Ecosystem) {
			ps.add(f+".ecosystem", "must be a lowercase name")
		}
		if in.Command == "" {
			ps.add(f+".command", "is required")
		}
	}
	for i, m := range c.Maintainers {
		if m.Name == "" {
			ps.add(fmt.Sprintf("maintainers[%d].name", i), "is required")
		}
	}

	r := c.Release
	if r == nil {
		ps.add("release", "is required")
		return
	}
	release(ps, "release", r.Tag, r.Commit, r.Date)
	if r.NotesURL != "" {
		if _, msg := parseHTTPS(r.NotesURL); msg != "" {
			ps.add("release.notes_url", "%s", msg)
		}
	}
	if len(r.Previous) > MaxPrevious {
		ps.add("release.previous", "has %d entries, more than %d", len(r.Previous), MaxPrevious)
	}
	for i, p := range r.Previous {
		release(ps, fmt.Sprintf("release.previous[%d]", i), p.Tag, p.Commit, p.Date)
	}
}

func (c *Card) validateBuiltIn(ps *problems, id ID) {
	if c.Vendor != "" && !slugRE.MatchString(c.Vendor) {
		ps.add("vendor", "must be a lowercase name")
	} else if vendor, _, _ := strings.Cut(id.Path, "/"); id.Kind == KindPlatform && c.Vendor != vendor {
		ps.add("vendor", "must match the vendor in package_id")
	}
	if c.DocsURL != "" {
		if _, msg := parseHTTPS(c.DocsURL); msg != "" {
			ps.add("docs_url", "%s", msg)
		}
	}
	for i, u := range c.Use {
		f := fmt.Sprintf("use[%d]", i)
		if !slugRE.MatchString(u.Lang) {
			ps.add(f+".lang", "must be a lowercase name")
		}
		if u.Import == "" && u.Link == "" {
			ps.add(f, "needs import or link")
		}
	}
	for _, k := range sortedMapKeys(c.Availability) {
		a, f := c.Availability[k], "availability."+pathKey(k)
		if !slugRE.MatchString(k) {
			ps.add(f, "key must be a lowercase name")
		}
		if a.Introduced == "" {
			ps.add(f+".introduced", "is required")
		}
		for _, v := range []struct{ name, val string }{
			{"introduced", a.Introduced}, {"deprecated", a.Deprecated}, {"obsoleted", a.Obsoleted},
		} {
			if v.val != "" && !versionRE.MatchString(v.val) {
				ps.add(f+"."+v.name, "must be a version")
			}
		}
		if a.ReplacedBy != "" {
			if by, err := ParseID(a.ReplacedBy); err != nil || by.Kind == KindPackage {
				ps.add(f+".replaced_by", "must be the id of a built-in card")
			}
		}
	}
	for _, k := range sortedMapKeys(c.DistroPackages) {
		f := "distro_packages." + pathKey(k)
		if !slugRE.MatchString(k) {
			ps.add(f, "key must be a lowercase name")
		}
		if !versionRE.MatchString(c.DistroPackages[k]) { // the same characters as a version
			ps.add(f, "must be a package name")
		}
	}
	if s := c.SourceIndex; s == nil {
		ps.add("source_index", "is required")
	} else {
		if !slugRE.MatchString(s.Name) {
			ps.add("source_index.name", "must be a lowercase name")
		}
		if !validTime(s.ObservedAt) {
			ps.add("source_index.observed_at", timeMessage)
		}
	}
}

func release(ps *problems, field, tag, commit, date string) {
	if !tagRE.MatchString(tag) {
		ps.add(field+".tag", "must be a git tag")
	}
	if !commitRE.MatchString(commit) {
		ps.add(field+".commit", "must be 40 lowercase hex digits")
	}
	if !validTime(date) {
		ps.add(field+".date", timeMessage)
	}
}

const (
	timeLayout  = "2006-01-02T15:04:05Z"
	timeMessage = "must be a UTC time such as 2026-12-01T00:00:00Z"
)

// validTime accepts exactly one spelling of each instant, so hashes are stable.
func validTime(s string) bool {
	t, err := time.Parse(timeLayout, s)
	return err == nil && t.Format(timeLayout) == s
}

func oneOf[T ~string](ps *problems, field string, v T, allowed ...T) bool {
	if slices.Contains(allowed, v) {
		return true
	}
	ps.add(field, "must be one of %v", allowed)
	return false
}

func slugs(ps *problems, field string, vals []string) {
	for i, v := range vals {
		if !slugRE.MatchString(v) {
			ps.add(fmt.Sprintf("%s[%d]", field, i), "must be a lowercase name")
		} else if slices.Contains(vals[:i], v) {
			ps.add(fmt.Sprintf("%s[%d]", field, i), "is repeated")
		}
	}
}

func cardIDs(ps *problems, field string, ids []string) {
	for i, s := range ids {
		if _, err := ParseID(s); err != nil {
			ps.add(fmt.Sprintf("%s[%d]", field, i), "%s", err)
		}
	}
}

func repoPath(ps *problems, field, p string) {
	if p == "" {
		return
	}
	if path.IsAbs(p) || path.Clean(p) != p || p == "." || p == ".." || strings.HasPrefix(p, "../") || strings.ContainsAny(p, `:\`) {
		ps.add(field, "must be a relative path inside the repo")
	}
}

// parseHTTPS parses an absolute https URL. The message says what is wrong.
func parseHTTPS(s string) (*url.URL, string) {
	if s == "" {
		return nil, "is required"
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || !hostRE.MatchString(strings.ToLower(u.Hostname())) ||
		u.User != nil || strings.ContainsAny(s, " \\\"'<>`") || hasDotSegment(u.Path) {
		return nil, "must be a plain https URL"
	}
	return u, ""
}

func hasDotSegment(p string) bool {
	for s := range strings.SplitSeq(p, "/") {
		if s == "." || s == ".." {
			return true
		}
	}
	return false
}

// hidden reports characters a reader can't see or that reorder what they see:
// controls, format characters (bidi, zero-width, tags), line and paragraph
// separators, other characters that Unicode says to show as nothing, and
// variation selectors other than the common emoji one.
func hidden(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point) ||
		unicode.Is(unicode.Variation_Selector, r) && r != 0xFE0F
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// modulePath is a host and any path below it, as in go.uber.org/zap or gocloud.dev.
var modulePath = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(/[A-Za-z0-9_~-][A-Za-z0-9._~-]*)*$`)
