package index

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// Get returns one package, or nil when the index doesn't have it. Unlike Find it
// returns packages of any status.
func (db *DB) Get(id string) (*Row, error) {
	r, err := scanRow(db.sql.QueryRow("SELECT "+rowColumns+" FROM packages p LEFT JOIN signals s ON s.package_id = p.package_id WHERE p.package_id = ?", id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

// Card reads the row's card and verifies it again.
func (db *DB) Card(r *Row) (*card.Card, error) {
	if r.Source != "local" {
		return ReadCard(db.home, r.CardHash)
	}
	l, hash, err := readLocal(db.home, r.PackageID)
	if err != nil {
		return nil, err
	}
	if hash != r.CardHash {
		return nil, errors.New("the local card changed after the index was built")
	}
	if l.GuidanceEdited && l.Card.Guidance != nil {
		l.Card.Guidance.Source = "" // see home.LocalCard
	}
	return l.Card, nil
}

// Has reports which of these packages the index has.
func (db *DB) Has(ids []string) (map[string]bool, error) {
	list, err := json.Marshal(append([]string{}, ids...))
	if err != nil {
		return nil, err
	}
	found, err := db.strings("SELECT package_id FROM packages WHERE package_id IN (SELECT value FROM json_each(?))", string(list))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}

// SimilarIDs returns up to five package ids close to one that wasn't found.
func (db *DB) SimilarIDs(id string) ([]string, error) {
	ids, err := db.strings("SELECT package_id FROM packages WHERE replaced_by IS NULL ORDER BY package_id")
	if err != nil {
		return nil, err
	}
	base := func(s string) string { return s[strings.LastIndexAny(s, "/:")+1:] }
	names := make([]string, len(ids))
	for i, s := range ids {
		names[i] = base(s)
	}
	var out []string
	for _, n := range Closest(base(id), names) {
		for i, name := range names {
			if name == n && len(out) < maxSuggestions {
				out = append(out, ids[i])
			}
		}
	}
	return out, nil
}

// Keywords lists the vocabulary by name. With a prefix it lists the keywords
// whose name or a synonym starts with it.
func (db *DB) Keywords(prefix string) ([]Keyword, error) {
	rows, err := db.sql.Query(`SELECT k.keyword, k.parent, k.meaning, COALESCE((SELECT json_group_array(synonym) FROM keyword_synonyms y WHERE y.keyword = k.keyword), '[]')
 FROM keywords k ORDER BY k.keyword`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Keyword
	for rows.Next() {
		var k Keyword
		var synonyms string
		if err := rows.Scan(&k.Keyword, &k.Parent, &k.Meaning, &synonyms); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(synonyms), &k.Synonyms); err != nil {
			return nil, err
		}
		slices.Sort(k.Synonyms)
		starts := func(s string) bool { return strings.HasPrefix(s, prefix) }
		if starts(k.Keyword) || slices.ContainsFunc(k.Synonyms, starts) {
			out = append(out, k)
		}
	}
	return out, rows.Err()
}

// ResolveKeyword returns the vocabulary's name for a keyword or a synonym. When
// there is none, ok is false and similar lists close names.
func (db *DB) ResolveKeyword(name string) (keyword string, similar []string, ok bool, err error) {
	name = NormalizeName(name)
	err = db.sql.QueryRow(`SELECT keyword FROM keywords WHERE keyword = ?1
 UNION ALL SELECT keyword FROM keyword_synonyms WHERE synonym = ?1`, name).Scan(&keyword)
	if err == nil {
		return keyword, nil, true, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", nil, false, err
	}
	all, err := db.Keywords("")
	if err != nil {
		return "", nil, false, err
	}
	var names []string
	target := map[string]string{}
	for _, k := range all {
		for _, s := range append([]string{k.Keyword}, k.Synonyms...) {
			names = append(names, s)
			target[s] = k.Keyword
		}
	}
	for _, s := range Closest(name, names) {
		similar = append(similar, target[s])
	}
	return "", uniq(similar), false, nil
}

// Modules lists the module catalogue in its own order.
func (db *DB) Modules() ([]Module, error) {
	return details[Module](db, "SELECT detail FROM modules ORDER BY position")
}

// Blueprints lists the recommended architectures in their own order.
func (db *DB) Blueprints() ([]Blueprint, error) {
	return details[Blueprint](db, "SELECT detail FROM blueprints ORDER BY position")
}

func details[T any](db *DB, query string) ([]T, error) {
	list, err := db.strings(query)
	if err != nil {
		return nil, err
	}
	out := make([]T, len(list))
	for i, s := range list {
		if err := json.Unmarshal([]byte(s), &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// TagValues lists the values that cards have for lang, platform or runtime.
func (db *DB) TagValues(kind string) ([]string, error) {
	return db.strings("SELECT DISTINCT value FROM tags WHERE kind = ? ORDER BY value", kind)
}

func (db *DB) strings(query string, args ...any) ([]string, error) {
	rows, err := db.sql.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

const maxSuggestions = 5

// Closest returns up to five names close to s, nearest first: names that
// contain it or are contained in it, and names a few letters away.
func Closest(s string, names []string) []string {
	type match struct {
		name string
		dist int
	}
	var found []match
	for _, n := range uniqSorted(names) {
		d := distance(s, n)
		if d <= max(1, min(len(s), len(n))/3) {
			found = append(found, match{n, d})
		} else if len(s) >= 3 && len(n) >= 3 && (strings.Contains(n, s) || strings.Contains(s, n)) {
			found = append(found, match{n, d})
		}
	}
	slices.SortStableFunc(found, func(a, b match) int { return cmp.Compare(a.dist, b.dist) })
	var out []string
	for _, m := range found[:min(len(found), maxSuggestions)] {
		out = append(out, m.name)
	}
	return out
}

func uniqSorted(list []string) []string {
	list = slices.Clone(list)
	slices.Sort(list)
	return slices.Compact(list)
}

// distance is the Levenshtein distance in bytes.
func distance(a, b string) int {
	if len(a) > 100 || len(b) > 100 {
		return max(len(a), len(b))
	}
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		prev := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := prev
			if a[i] != b[j] {
				cost++
			}
			prev = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
