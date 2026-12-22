package builtin

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"gopkg.in/yaml.v3"
)

// Seed is a seed list: ledger/seeds/platforms/<vendor>.yaml or
// ledger/seeds/stdlib/<lang>.yaml.
type Seed struct {
	Vendor string `yaml:"vendor"` // platform lists
	Lang   string `yaml:"lang"`   // standard-library lists
	// Modules groups the entries by the module of spec section 3.3 they serve
	// first. The group "other" holds the rest. The grouping is for readers of the
	// list; cards carry only keywords.
	Modules map[string][]Entry `yaml:"modules"`
}

// Entry chooses one built-in.
type Entry struct {
	// Name is the path in the vendor's index: net/http for Go, cryptokit or
	// foundation/xmlparser for Apple.
	Name     string        `yaml:"name"`
	Keywords []string      `yaml:"keywords"`
	Summary  string        `yaml:"summary"` // replaces the vendor's sentence
	Guidance *SeedGuidance `yaml:"guidance"`
	// SDKModule is for an Apple library that the documentation index lacks: the
	// module to import, such as SQLite3. The card's facts then come from the
	// SDKs alone, and Summary is required.
	SDKModule string `yaml:"sdk_module"`
}

// SeedGuidance is starting guidance. Check is required: the directory in this
// repo with the program that verifies every claim, and its recorded output or,
// for Go, the test that "go test ./..." runs.
type SeedGuidance struct {
	Check        string   `yaml:"check"`
	UseWhen      []string `yaml:"use_when"`
	AvoidWhen    []string `yaml:"avoid_when"`
	Alternatives []string `yaml:"alternatives"`
	Pitfalls     []string `yaml:"pitfalls"`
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

// ParseSeed reads a seed list. It refuses unknown fields and repeated names.
func ParseSeed(data []byte) (*Seed, error) {
	var s Seed
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, errors.New("seed: more than one document")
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
		case e.SDKModule != "" && (s.Vendor != "apple" || e.Summary == "" || !swiftModuleRE.MatchString(e.SDKModule)):
			return nil, fmt.Errorf("seed: %s needs a summary and a valid module name, in the list for apple", e.Name)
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
