// Package dataset builds, signs, publishes and syncs datasets: tag-query views
// over cards, shipped as a base archive, one cumulative delta and a signed
// manifest. See docs/registry-spec.md section 7.
//
// The build side is [ParseDefinition], [Definition.Select], [Snapshot.Base],
// [Delta], [NewManifest], [Sign] and [Publish]. [Compact] turns a base and its
// delta into the next base. The client side is [Sync] and [Status].
//
// Nothing here makes card text safe to print; see package card.
package dataset

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// Files a dataset can hold besides its cards.
const (
	IndexFile      = "index.jsonl" // built from the cards, never supplied
	SignalsFile    = "signals.jsonl"
	KeywordsFile   = "keywords.yaml"
	ModulesFile    = "modules.yaml"
	BlueprintsFile = "blueprints.yaml"
	GapsFile       = "gaps.jsonl"
	SharedFile     = "shared.jsonl"
	SurveysFile    = "surveys.jsonl"

	changesFile = "changes.jsonl" // deltas only
)

// extraFiles are the files a caller supplies, in archive order.
var extraFiles = []string{
	SignalsFile, KeywordsFile, ModulesFile, BlueprintsFile, GapsFile, SharedFile, SurveysFile,
}

// Visibility says who may read a dataset.
type Visibility string

const (
	Public  Visibility = "public"
	Private Visibility = "private" // company-internal; may hold private cards
)

// Definition is a dataset definition, datasets/<id>.yaml in the ledger.
type Definition struct {
	ID            string        `yaml:"id"`
	Title         string        `yaml:"title"`
	Query         string        `yaml:"query"`
	IncludeStatus []card.Status `yaml:"include_status"` // empty means active and deprecated
	BaseSchedule  Schedule      `yaml:"base_schedule"`
	Visibility    Visibility    `yaml:"visibility"`
}

// Schedule is when a dataset's base is rebuilt.
type Schedule struct {
	WeekOfMonth int    `yaml:"week_of_month"` // 1 to 4
	Weekday     string `yaml:"weekday"`       // mon to sun
}

var (
	idRE     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	baseIDRE = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*$`)
	hashRE   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ParseID splits a dataset id. A public dataset is a plain name, such as go-linux,
// and company is "". A company's dataset has the company's prefix, as in
// acme/platform (spec section 16.8). Each part is a lowercase slug of at most 64
// bytes, so an id is safe in a path and a URL. The prefixes of built-in cards name
// no company.
func ParseID(id string) (company, name string, err error) {
	name = id
	company, rest, slash := strings.Cut(id, "/")
	if slash {
		name = rest
	} else {
		company = ""
	}
	ok := func(s string) bool { return len(s) <= 64 && idRE.MatchString(s) }
	if !ok(name) || slash && (!ok(company) || company == string(card.KindPlatform) || company == string(card.KindStdlib)) {
		return "", "", fmt.Errorf("dataset: invalid dataset id %.80q", id)
	}
	return company, name, nil
}

func checkID(id string) error {
	_, _, err := ParseID(id)
	return err
}

// ParseDefinition reads and checks one definition. Unknown fields are refused.
func ParseDefinition(data []byte) (*Definition, error) {
	var d Definition
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("dataset: definition: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, errors.New("dataset: definition: more than one document")
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return &d, nil
}

// Validate checks a definition.
func (d *Definition) Validate() error {
	if err := checkID(d.ID); err != nil {
		return err
	}
	bad := func(format string, args ...any) error {
		return fmt.Errorf("dataset: definition %s: %s", d.ID, fmt.Sprintf(format, args...))
	}
	if d.Title == "" {
		return bad("title is missing")
	}
	if _, err := ParseQuery(d.Query); err != nil {
		return bad("%v", err)
	}
	for _, s := range d.IncludeStatus {
		switch s {
		case card.StatusActive, card.StatusDeprecated, card.StatusSuspended, card.StatusYanked, card.StatusRemoved:
		default:
			return bad("unknown status %q", s)
		}
	}
	if w := d.BaseSchedule.WeekOfMonth; w < 1 || w > 4 {
		return bad("base_schedule.week_of_month must be 1 to 4")
	}
	if !slices.Contains([]string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, d.BaseSchedule.Weekday) {
		return bad("base_schedule.weekday must be mon to sun")
	}
	if d.Visibility != Public && d.Visibility != Private {
		return bad("visibility must be public or private")
	}
	// Clients take a public dataset only from the public source, and a private one
	// only from the company in its id.
	if company, _, _ := ParseID(d.ID); (company != "") != (d.Visibility == Private) {
		return bad("a private dataset's id is <company>/<name>, and a public one's has no slash")
	}
	return nil
}

func (d *Definition) includes(s card.Status) bool {
	if len(d.IncludeStatus) == 0 {
		return s == card.StatusActive || s == card.StatusDeprecated
	}
	return slices.Contains(d.IncludeStatus, s)
}

// Query is a parsed dataset query: tag terms that must all match, such as
// lang:swift AND platform:macos. There is no OR, NOT or grouping.
type Query struct{ terms []term }

type term struct{ field, value string }

var tagValueRE = regexp.MustCompile(`^[a-z0-9][a-z0-9.+_-]*$`)

// ParseQuery parses a query. The fields are lang, platform and runtime.
func ParseQuery(s string) (Query, error) {
	var q Query
	words := strings.Fields(s)
	if len(words) == 0 {
		return q, errors.New("query is empty")
	}
	for i, w := range words {
		if i%2 == 1 {
			if w != "AND" {
				return Query{}, fmt.Errorf("query: expected AND, found %.40q", w)
			}
			continue
		}
		field, value, _ := strings.Cut(w, ":")
		if field != "lang" && field != "platform" && field != "runtime" {
			return Query{}, fmt.Errorf("query: %.40q is not lang:, platform: or runtime: with a value", w)
		}
		if !tagValueRE.MatchString(value) {
			return Query{}, fmt.Errorf("query: invalid value in %.40q", w)
		}
		q.terms = append(q.terms, term{field, value})
	}
	if len(words)%2 == 0 {
		return Query{}, errors.New("query ends with AND")
	}
	return q, nil
}

// Match reports whether the card has every tag the query names.
func (q Query) Match(c *card.Card) bool {
	if c.Tags == nil || len(q.terms) == 0 {
		return false
	}
	for _, t := range q.terms {
		var have []string
		switch t.field {
		case "lang":
			have = c.Tags.Lang
		case "platform":
			have = c.Tags.Platform
		case "runtime":
			have = c.Tags.Runtime
		}
		if !slices.Contains(have, t.value) {
			return false
		}
	}
	return true
}

// CardPath returns the path of a card version, relative to the dataset root.
func CardPath(hash string) string { return "cards/" + hash + ".json" }

// ManifestPath returns the path of a dataset's manifest.
func ManifestPath(dataset string) string { return "datasets/" + dataset + "/manifest.json" }

// BasePath returns the path of a base archive.
func BasePath(dataset, baseID string) string {
	return "datasets/" + dataset + "/base/" + baseID + ".tar.zst"
}

// DeltaPath returns the path of a delta archive.
func DeltaPath(dataset, baseID string, seq int) string {
	return fmt.Sprintf("datasets/%s/delta/%s-%d.tar.zst", dataset, baseID, seq)
}
