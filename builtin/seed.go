package builtin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// Seed is a seed list: ledger/seeds/platforms/<vendor>.yaml or
// ledger/seeds/stdlib/<lang>.yaml.
type Seed struct {
	Vendor string `json:"vendor"` // platform lists
	Lang   string `json:"lang"`   // standard-library lists
	// Modules groups the entries by the module of spec section 3.3 they serve
	// first. The group "other" holds the rest. The grouping is for readers of the
	// list; cards carry only keywords.
	Modules map[string][]Entry `json:"modules"`
}

// Entry chooses one built-in.
type Entry struct {
	// Name is the path in the vendor's index: net/http for Go, cryptokit or
	// foundation/xmlparser for Apple.
	Name     string        `json:"name"`
	Keywords []string      `json:"keywords"`
	Summary  string        `json:"summary"` // replaces the vendor's sentence
	Guidance *SeedGuidance `json:"guidance"`
}

// SeedGuidance is starting guidance. Check is required: the directory in this
// repo with the program that verifies every claim, and its recorded output.
type SeedGuidance struct {
	Check        string   `json:"check"`
	UseWhen      []string `json:"use_when"`
	AvoidWhen    []string `json:"avoid_when"`
	Alternatives []string `json:"alternatives"`
	Pitfalls     []string `json:"pitfalls"`
}

func (g *SeedGuidance) card() *card.Guidance {
	if g == nil {
		return nil
	}
	return &card.Guidance{
		UseWhen: g.UseWhen, AvoidWhen: g.AvoidWhen, Alternatives: g.Alternatives, Pitfalls: g.Pitfalls,
		Source: card.SourceEvaluator, // the only source a built-in card may have
	}
}

// ParseSeed reads a seed list. It accepts the subset of YAML described on
// parseYAML and refuses unknown fields and repeated names.
func ParseSeed(data []byte) (*Seed, error) {
	tree, err := parseYAML(data)
	if err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	b, err := json.Marshal(tree)
	if err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	var s Seed
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	if (s.Vendor == "") == (s.Lang == "") {
		return nil, errors.New("seed: needs either vendor or lang")
	}
	seen := map[string]bool{}
	for _, e := range s.Entries() {
		switch {
		case e.Name == "":
			return nil, errors.New("seed: an entry has no name")
		case seen[e.Name]:
			return nil, fmt.Errorf("seed: %s is listed twice", e.Name)
		case len(e.Keywords) == 0:
			return nil, fmt.Errorf("seed: %s has no keywords", e.Name)
		case e.Guidance != nil && e.Guidance.Check == "":
			return nil, fmt.Errorf("seed: %s has guidance without a check", e.Name)
		}
		seen[e.Name] = true
	}
	return &s, nil
}

// Entries returns the entries of all modules, sorted by name.
func (s *Seed) Entries() []Entry {
	var es []Entry
	for _, m := range slices.Sorted(maps.Keys(s.Modules)) {
		es = append(es, s.Modules[m]...)
	}
	slices.SortStableFunc(es, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return es
}
