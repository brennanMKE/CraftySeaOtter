package ingest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Vocabulary is the keyword vocabulary (spec section 3.1).
type Vocabulary struct {
	Keywords []string
	resolve  map[string]string // keyword or synonym to keyword
	parent   map[string]string // keyword to parent
}

// TopicKeywords maps a repo's topics to keywords. Topics are chosen to be found
// and name what a package relates to, not only what it is for: an authorization
// library may carry oidc and saml. So a topic counts only if the text, the repo's
// name and description, says the topic or its keyword too.
func (v *Vocabulary) TopicKeywords(topics []string, text string) []string {
	var out []string
	for _, t := range topics {
		if k, ok := v.Resolve(t); ok && !slices.Contains(out, k) && (says(text, t) || says(text, k)) {
			out = append(out, k)
		}
	}
	return out
}

// Covers reports whether a keyword is the parent of one in the list. A search for
// the parent finds the card already.
func (v *Vocabulary) Covers(list []string, keyword string) bool {
	return slices.ContainsFunc(list, func(k string) bool { return v.parent[k] == keyword })
}

// says reports whether text has the words of a name such as structured-logging, in
// order, in any case, singular or plural.
func says(text, name string) bool {
	words := func(s string) string {
		var b strings.Builder
		b.WriteByte(' ')
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			b.WriteString(strings.TrimSuffix(w, "s"))
			b.WriteByte(' ')
		}
		return b.String()
	}
	return strings.Contains(words(text), words(name))
}

// Resolve maps a repo topic, in any case, to a keyword. It fits Builder.Keyword.
func (v *Vocabulary) Resolve(topic string) (string, bool) {
	k, ok := v.resolve[strings.ToLower(topic)]
	return k, ok
}

// ParseVocabulary reads vocab/keywords.yaml.
func ParseVocabulary(data []byte) (*Vocabulary, error) {
	var f struct {
		Schema   int `yaml:"schema"`
		Keywords []struct {
			Keyword  string   `yaml:"keyword"`
			Meaning  string   `yaml:"meaning"`
			Parent   string   `yaml:"parent"`
			Synonyms []string `yaml:"synonyms"`
		} `yaml:"keywords"`
	}
	if err := decodeYAML(data, &f); err != nil {
		return nil, fmt.Errorf("vocabulary: %w", err)
	}
	if f.Schema != 1 || len(f.Keywords) == 0 {
		return nil, errors.New("vocabulary: it is empty or has another schema")
	}
	v := &Vocabulary{resolve: map[string]string{}, parent: map[string]string{}}
	for _, k := range f.Keywords {
		v.Keywords = append(v.Keywords, k.Keyword)
		if k.Parent != "" {
			v.parent[k.Keyword] = k.Parent
		}
		for _, w := range append([]string{k.Keyword}, k.Synonyms...) {
			if _, ok := v.resolve[w]; ok || w == "" {
				return nil, fmt.Errorf("vocabulary: %.40q is empty or listed twice", w)
			}
			v.resolve[w] = k.Keyword
		}
	}
	return v, nil
}

// Seed is a package chosen for the registry's start (spec section 6.4.1). Except
// for the repo, the module and the keywords, its fields are what the forge said on
// the day it was checked; they are compared, never copied to a card.
type Seed struct {
	Module     string     `yaml:"module"`
	Repo       string     `yaml:"repo"`
	Package    string     `yaml:"package"` // Go module path
	RepoID     int64      `yaml:"repo_id"`
	Keywords   []string   `yaml:"keywords"`
	Platform   []string   `yaml:"platform"` // overrides the builder's default
	License    string     `yaml:"license"`
	Created    string     `yaml:"created"`
	Stars      int        `yaml:"stars"`
	LatestTag  string     `yaml:"latest_tag"`
	LatestDate string     `yaml:"latest_tag_date"`
	Archived   bool       `yaml:"archived"`
	Fork       bool       `yaml:"fork"`
	Dependents Dependents `yaml:"dependents"`
	Source     []string   `yaml:"source"`
	Checked    string     `yaml:"checked"`
}

// Dependents is a recorded count of public packages that depend on a package.
type Dependents struct {
	Count   int    `yaml:"count"`
	Package string `yaml:"package"`
	Source  string `yaml:"source"`
}

// ParseSeeds reads seeds/<ecosystem>.yaml. ledger/check.py checks the list's own
// rules; this checks only what the seed job relies on.
func ParseSeeds(data []byte) (ecosystem string, seeds []Seed, err error) {
	var f struct {
		Schema    int    `yaml:"schema"`
		Ecosystem string `yaml:"ecosystem"`
		Seeds     []Seed `yaml:"seeds"`
		Rejected  []any  `yaml:"rejected"`
	}
	if err := decodeYAML(data, &f); err != nil {
		return "", nil, fmt.Errorf("seeds: %w", err)
	}
	if f.Schema != 1 || f.Ecosystem != "go" && f.Ecosystem != "swift" {
		return "", nil, errors.New("seeds: unknown schema or ecosystem")
	}
	var seen []string
	for _, s := range f.Seeds {
		id := strings.ToLower(s.Repo)
		if _, _, err := ParseRepo(s.Repo); err != nil || s.RepoID == 0 || slices.Contains(seen, id) {
			return "", nil, fmt.Errorf("seeds: %.80q is invalid, repeated or has no repo_id", s.Repo)
		}
		seen = append(seen, id)
	}
	return f.Ecosystem, f.Seeds, nil
}

func decodeYAML(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("more than one document")
	}
	return nil
}
