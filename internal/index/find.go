package index

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

const (
	// MaxBuiltins is the most built-ins listed ahead of packages.
	MaxBuiltins = 5
	// MaxIncubating is the most incubating packages listed after the others.
	MaxIncubating = 3
	maxWords      = 32
)

// Builtins says how find treats platform and stdlib cards.
type Builtins string

const (
	BuiltinInclude Builtins = "include"
	BuiltinOnly    Builtins = "only"
	BuiltinExclude Builtins = "exclude"
)

// Query is one lookup. Its lists are ORed inside and ANDed with each other,
// except Keywords, which must all match unless AnyKeyword is set.
type Query struct {
	Words         []string
	AnyWord       bool // one of the words is enough, instead of half of them
	Lang          []string
	Platform      []string
	Runtime       []string
	Keywords      []string // resolved names; see ResolveKeyword
	AnyKeyword    bool
	Module        string
	MinDependents int
	Activity      []string // nil means any
	Status        []string // nil means any
	Targets       map[string]string
	Builtin       Builtins
	NoLocal       bool // leave out cards made on this machine
	Limit         int

	// Priority returns a company's priority (spec section 16.6). Public
	// packages have PublicPriority. nil gives every company 100.
	Priority       func(company string) int
	PublicPriority int
	// BuiltinsFirst lists built-ins ahead of a company's own cards too.
	BuiltinsFirst bool

	only []string // if not nil, just these packages
}

// Results is the outcome of a query.
type Results struct {
	Rows []*Row
	// MoreBuiltins is how many matching built-ins the caps left out.
	MoreBuiltins int
	// Unavailable lists built-ins that match but that the project's minimum
	// versions rule out, best first.
	Unavailable []Unavailable
}

// Unavailable says why a built-in can't be used at a minimum version.
type Unavailable struct {
	PackageID  string `json:"package_id"`
	Platform   string `json:"platform"`
	Target     string `json:"target"`
	Introduced string `json:"introduced"`
	Obsoleted  string `json:"obsoleted,omitempty"`
}

// Row is a package in the index.
type Row struct {
	PackageID         string
	Name              string
	Summary           string
	Repo              string
	License           string
	Status            string
	LatestTag         string
	LatestReleaseDate string
	Guidance          string
	GuidanceStale     bool
	Overlay           bool
	CardHash          string
	Source            string
	Unsigned          bool // the source has no key
	Company           string
	Kind              string
	Stage             string
	ReplacedBy        string
	Fallback          bool     // a newer version of the card may have been refused
	Activity          string   // "" for built-ins
	Signals           *Signals // nil when there are none

	Keywords     []string
	Lang         []string
	Platform     []string
	Runtime      []string
	AvoidWhen    []string
	Pitfalls     int // how many the card lists
	Availability map[string]card.Availability
}

// BuiltIn reports whether the row ships with a platform or a language.
func (r *Row) BuiltIn() bool { return r.Kind != string(card.KindPackage) }

const rowColumns = `p.package_id, p.name, p.summary, p.repo, p.license, p.status, p.latest_tag, p.latest_release_date,
 p.guidance, p.guidance_stale, p.overlay, p.card_hash, p.source, p.unsigned, p.company, p.kind, p.stage, COALESCE(p.replaced_by, ''), p.fallback, p.detail,
 s.stars, s.forks, s.open_issues, COALESCE(s.created_at, ''), COALESCE(s.pushed_at, ''), COALESCE(s.last_release_date, ''), s.releases_12m,
 s.commits_90d, s.contributors_12m, s.dependents_public, s.reported_users, COALESCE(s.archived, 0), COALESCE(s.activity, ''), COALESCE(s.observed_at, '')`

func scanRow(scan func(...any) error, extra ...any) (*Row, error) {
	var r Row
	var s Signals
	var d string
	dest := []any{&r.PackageID, &r.Name, &r.Summary, &r.Repo, &r.License, &r.Status, &r.LatestTag, &r.LatestReleaseDate,
		&r.Guidance, &r.GuidanceStale, &r.Overlay, &r.CardHash, &r.Source, &r.Unsigned, &r.Company, &r.Kind, &r.Stage, &r.ReplacedBy, &r.Fallback, &d,
		&s.Stars, &s.Forks, &s.OpenIssues, &s.CreatedAt, &s.PushedAt, &s.LastReleaseDate, &s.Releases12m,
		&s.Commits90d, &s.Contributors12m, &s.DependentsPublic, &s.ReportedUsers, &s.Archived, &r.Activity, &s.ObservedAt}
	if err := scan(append(dest, extra...)...); err != nil {
		return nil, err
	}
	if s != (Signals{}) {
		r.Signals = &s
	}
	var det detail
	if err := json.Unmarshal([]byte(d), &det); err != nil {
		return nil, err
	}
	r.Keywords, r.Lang, r.Platform, r.Runtime, r.AvoidWhen, r.Availability = det.Keywords, det.Lang, det.Platform, det.Runtime, det.AvoidWhen, det.Availability
	r.Pitfalls = det.Pitfalls
	return &r, nil
}

// clause collects SQL and its arguments. Every value is an argument.
type clause struct {
	sql  strings.Builder
	args []any
}

func (c *clause) add(sql string, args ...any) {
	c.sql.WriteString(sql)
	c.args = append(c.args, args...)
}

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func anys[T any](list []T) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return out
}

// The groups a result can fall in.
const (
	groupPackage = iota
	groupBuiltin
	groupIncubating
)

// Find runs a query. The order is fixed (spec sections 8.5 and 16.6):
//
//  1. A company's cards, then built-ins, then public packages, then incubating
//     packages from any source.
//  2. Within each: text match when there are words, then the number of the asked
//     keywords a card has, then activity, public dependents, stars and id.
//
// Query.Limit covers the whole list. Built-ins ahead of packages take at most
// MaxBuiltins places and at most half of the list, so a short list still shows
// packages.
func (db *DB) Find(q Query) (*Results, error) {
	res := &Results{}
	if q.Limit <= 0 {
		return res, nil
	}
	if q.Builtin == "" {
		q.Builtin = BuiltinInclude
	}
	if q.Priority == nil {
		q.Priority = func(string) int { return 100 }
	}
	var c clause
	c.add("WITH ")
	score, from := "0", "packages p"
	if terms, err := db.matchTerms(q.Words); err != nil {
		return nil, err
	} else if len(terms) > 0 {
		// A card must contain at least half of the words. BM25 alone would list
		// every card that has any one of them, so a search for something the index
		// lacks would never come back empty. TestRealQueries measures this.
		need := (len(terms) + 1) / 2
		if q.AnyWord {
			need = 1
		}
		c.add("hit(id) AS (")
		for i, t := range terms {
			if i > 0 {
				c.add(" UNION ALL ")
			}
			c.add("SELECT rowid FROM cards_fts WHERE cards_fts MATCH ?", t)
		}
		c.add("), enough(id) AS MATERIALIZED (SELECT id FROM hit GROUP BY id HAVING count(*) >= ?)", need)
		// Weights: package_id, name, summary, keywords, use_when, avoid_when.
		c.add(", txt(id, score) AS MATERIALIZED (SELECT rowid, bm25(cards_fts, 0, 10, 5, 5, 2, 0.5) FROM cards_fts WHERE cards_fts MATCH ?), ",
			"("+strings.Join(terms, ") OR (")+")")
		score, from = "txt.score", "enough JOIN txt ON txt.id = enough.id JOIN packages p ON p.id = enough.id"
	}

	asked := q.Keywords
	if q.Module != "" {
		kws, err := db.strings("SELECT keyword FROM module_keywords WHERE module = ?", q.Module)
		if err != nil {
			return nil, err
		}
		asked = uniq(append(slices.Clone(asked), kws...))
	}
	c.add("cand AS (SELECT p.id AS id, "+score+" AS score, (SELECT count(*) FROM package_keywords k WHERE k.package_id = p.package_id AND k.keyword IN ("+marks(len(asked))+")) AS hits,", anys(asked)...)
	c.add(` CASE WHEN p.kind <> 'package' THEN 1 WHEN p.stage = 'incubating' THEN 2 ELSE 0 END AS grp,
 CASE s.activity WHEN 'active' THEN 0 WHEN 'quiet' THEN 1 WHEN 'stale' THEN 3 WHEN 'archived' THEN 4 ELSE 2 END AS act,
 COALESCE(s.dependents_public, -1) AS deps, COALESCE(s.stars, -1) AS stars, p.package_id AS pid, `)
	companies, err := db.strings("SELECT DISTINCT company FROM packages WHERE company <> ''")
	if err != nil {
		return nil, err
	}
	c.add("CASE p.company")
	for _, name := range companies {
		c.add(" WHEN ? THEN ?", name, q.Priority(name))
	}
	c.add(" WHEN '' THEN ? END AS prio FROM "+from+" LEFT JOIN signals s ON s.package_id = p.package_id WHERE p.replaced_by IS NULL", q.PublicPriority)

	for _, f := range []struct {
		kind   string
		values []string
	}{{"lang", q.Lang}, {"platform", q.Platform}, {"runtime", q.Runtime}} {
		if len(f.values) > 0 {
			c.add(" AND p.package_id IN (SELECT package_id FROM tags WHERE kind = ? AND value IN ("+marks(len(f.values))+"))",
				append([]any{f.kind}, anys(f.values)...)...)
		}
	}
	const byKeyword = " AND p.package_id IN (SELECT package_id FROM package_keywords WHERE keyword IN ("
	if q.AnyKeyword && len(q.Keywords) > 0 {
		c.add(byKeyword+marks(len(q.Keywords))+"))", anys(q.Keywords)...)
	} else {
		for _, k := range q.Keywords {
			c.add(byKeyword+"?))", k)
		}
	}
	if q.Module != "" {
		c.add(" AND p.package_id IN (SELECT k.package_id FROM module_keywords m JOIN package_keywords k ON k.keyword = m.keyword WHERE m.module = ?)", q.Module)
	}
	if q.MinDependents > 0 {
		c.add(" AND (p.kind <> 'package' OR s.dependents_public >= ?)", q.MinDependents)
	}
	if q.Activity != nil {
		c.add(" AND (p.kind <> 'package' OR s.activity IN ("+marks(len(q.Activity))+"))", anys(q.Activity)...)
	}
	if q.Status != nil {
		c.add(" AND p.status IN ("+marks(len(q.Status))+")", anys(q.Status)...)
	}
	switch q.Builtin {
	case BuiltinOnly:
		c.add(" AND p.kind <> 'package'")
	case BuiltinExclude:
		c.add(" AND p.kind = 'package'")
	}
	if q.Builtin != BuiltinExclude && len(q.Targets) > 0 {
		out, err := db.unavailable(q.Targets)
		if err != nil {
			return nil, err
		}
		if len(out) > 0 {
			list, err := json.Marshal(sortedKeys(out))
			if err != nil {
				return nil, err
			}
			c.add(" AND p.package_id NOT IN (SELECT value FROM json_each(?))", string(list))
			hidden := q
			hidden.Targets, hidden.Builtin, hidden.Limit, hidden.only = nil, BuiltinOnly, len(out), sortedKeys(out)
			found, err := db.Find(hidden)
			if err != nil {
				return nil, err
			}
			for _, r := range found.Rows {
				res.Unavailable = append(res.Unavailable, out[r.PackageID])
			}
		}
	}
	if q.NoLocal {
		c.add(" AND p.source <> 'local'")
	}
	if q.only != nil {
		list, err := json.Marshal(q.only)
		if err != nil {
			return nil, err
		}
		c.add(" AND p.package_id IN (SELECT value FROM json_each(?))", string(list))
	}

	c.add(`), ranked AS (SELECT *, row_number() OVER (PARTITION BY grp ORDER BY prio DESC, score, hits DESC, act, deps DESC, stars DESC, pid) AS rn, count(*) OVER (PARTITION BY grp) AS total FROM cand)
SELECT `+rowColumns+`, r.grp, r.prio, r.total FROM ranked r JOIN packages p ON p.id = r.id LEFT JOIN signals s ON s.package_id = p.package_id
 WHERE r.rn <= CASE r.grp WHEN 2 THEN ? ELSE ? END ORDER BY r.grp, r.rn`, min(q.Limit, MaxIncubating), q.Limit)

	rows, err := db.sql.Query(c.sql.String(), c.args...)
	if err != nil {
		return nil, fmt.Errorf("searching the index: %w", err)
	}
	defer rows.Close()
	var private, public, builtin, incubating []*Row
	builtins := 0
	for rows.Next() {
		var group, prio, total int
		r, err := scanRow(rows.Scan, &group, &prio, &total)
		if err != nil {
			return nil, err
		}
		switch {
		case group == groupBuiltin:
			builtin, builtins = append(builtin, r), total
		case group == groupIncubating:
			incubating = append(incubating, r)
		case prio > q.PublicPriority:
			private = append(private, r)
		default:
			public = append(public, r)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("searching the index: %w", err)
	}
	if q.Builtin == BuiltinInclude && len(private)+len(public)+len(incubating) > 0 {
		builtin = builtin[:min(len(builtin), MaxBuiltins, (q.Limit+1)/2)]
	} else if q.Builtin == BuiltinInclude {
		builtin = builtin[:min(len(builtin), MaxBuiltins)]
	}
	list := slices.Concat(private, builtin, public, incubating)
	if q.BuiltinsFirst {
		list = slices.Concat(builtin, private, public, incubating)
	}
	res.Rows = list[:min(len(list), q.Limit)]
	res.MoreBuiltins = builtins
	for _, r := range res.Rows {
		if r.BuiltIn() {
			res.MoreBuiltins--
		}
	}
	return res, nil
}

// Words that say nothing about what a package does.
var stopWords = strings.Fields("a an and are as at be by can do for from have i in into is it its me my need needs of on or our should so some that the this to use using want we which will with you your")

// matchTerms turns the words of a query into FTS5 terms. Each is quoted, so
// nothing a person types is read as FTS5 syntax. A word that is a synonym also
// matches the keyword it stands for.
func (db *DB) matchTerms(words []string) ([]string, error) {
	var all, useful []string
	for _, w := range strings.Fields(strings.ToLower(strings.Join(words, " "))) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if w == "" || slices.Contains(all, w) {
			continue
		}
		all = append(all, w)
		if !slices.Contains(stopWords, w) {
			useful = append(useful, w)
		}
	}
	if len(useful) == 0 {
		useful = all
	}
	quote := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	var terms []string
	for _, w := range useful[:min(len(useful), maxWords)] {
		term := quote(w)
		var keyword string
		err := db.sql.QueryRow("SELECT keyword FROM keyword_synonyms WHERE synonym = ?", NormalizeName(w)).Scan(&keyword)
		if err == nil {
			term += " OR keywords : " + quote(keyword)
		} else if err != sql.ErrNoRows {
			return nil, err
		}
		terms = append(terms, term)
	}
	return terms, nil
}

// unavailable finds the built-ins that a project with these minimum versions
// can't use: introduced later than the target, or gone by then. A platform the
// card says nothing about doesn't count, and neither does a version that isn't
// a number, such as a distribution's code name.
func (db *DB) unavailable(targets map[string]string) (map[string]Unavailable, error) {
	out := map[string]Unavailable{}
	for _, platform := range sortedKeys(targets) {
		rows, err := db.sql.Query("SELECT package_id, introduced, obsoleted FROM availability WHERE platform = ?", platform)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var a card.Availability
			if err := rows.Scan(&id, &a.Introduced, &a.Obsoleted); err != nil {
				rows.Close()
				return nil, err
			}
			if !Available(a, targets[platform]) {
				out[id] = Unavailable{id, platform, targets[platform], a.Introduced, a.Obsoleted}
			}
		}
		if err := cmp.Or(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Available reports whether a built-in exists at a project's minimum version of
// a platform. The version "any" always passes.
func Available(a card.Availability, target string) bool {
	if !NumericVersion(target) {
		return true
	}
	if NumericVersion(a.Introduced) && CompareVersions(a.Introduced, target) > 0 {
		return false
	}
	return !NumericVersion(a.Obsoleted) || CompareVersions(a.Obsoleted, target) > 0
}
