package ingest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// ParseGuidance reads the content of .otto/guidance.yaml. The file has the fields
// of a card's guidance (spec section 3). Its source field is ignored, because the
// reader decides where guidance came from. Anchors, tags and null are refused.
func ParseGuidance(data []byte) (*card.Guidance, error) {
	m, err := parseYAML(data)
	if err != nil {
		return nil, err
	}
	var g card.Guidance
	if err := decodeInto(m, &g); err != nil {
		return nil, err
	}
	g.Source = ""
	if b, _ := json.Marshal(g); string(b) == "{}" || string(b) == `{"integration":{}}` {
		return nil, errors.New("the guidance is empty")
	}
	return &g, nil
}

// checkDirRE is where a program that verifies a package's guidance lives, from the
// root of this repo: checks/packages/<ecosystem>/<name>.
var checkDirRE = regexp.MustCompile(`^checks/packages/[a-z]+/[a-z0-9][a-z0-9_-]*(\.[a-z0-9_-]+)*$`)

// ParseReviewed reads guidance/<owner>/<name>.yaml of the ledger: guidance that the
// registry's reviewers wrote for a package that publishes none. The file has the
// fields of a card's guidance except source, needs written_for_release, and names in
// check the directory with the program that verifies it.
func ParseReviewed(data []byte) (g *card.Guidance, check string, err error) {
	m, err := parseYAML(data)
	if err != nil {
		return nil, "", err
	}
	check, _ = m["check"].(string)
	if !checkDirRE.MatchString(check) {
		return nil, "", errors.New("check must be a directory checks/packages/<ecosystem>/<name>")
	}
	delete(m, "check")
	if _, ok := m["source"]; ok {
		return nil, "", errors.New("source is not allowed; reviewed guidance is always the evaluator's")
	}
	g = new(card.Guidance)
	if err := decodeInto(m, g); err != nil {
		return nil, "", err
	}
	if g.WrittenForRelease == "" {
		return nil, "", errors.New("written_for_release is missing")
	}
	if len(g.UseWhen) == 0 {
		return nil, "", errors.New("use_when is missing")
	}
	g.Source = card.SourceEvaluator
	return g, check, nil
}

// decodeInto fills a struct from parsed YAML and refuses unknown fields. Blocks
// end in a newline, which only the minimal example could hold; it is dropped.
func decodeInto(m map[string]any, v any) error {
	b, err := json.Marshal(trimNewlines(m))
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return fmt.Errorf("%s has the wrong type", te.Field)
		}
		return errors.New(strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

func trimNewlines(v any) any {
	switch v := v.(type) {
	case string:
		return strings.TrimRight(v, "\n")
	case []any:
		for i := range v {
			v[i] = trimNewlines(v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = trimNewlines(v[k])
		}
	}
	return v
}

// checkGuidance runs the checks of spec section 6.8 on guidance as a part of c.
func checkGuidance(c *card.Card, g *card.Guidance) error {
	with := *c
	with.Guidance = g
	ps := with.Validate()
	probe := &card.Card{Repo: c.Repo, Guidance: g}
	return problemsError(append(ps, probe.Check(card.Policy{})...))
}

// Edit holds the fields that may be proposed for a card (spec section 8.6).
// Release facts, the license and install commands are not among them.
type Edit struct {
	Summary  string         `json:"summary"`
	Keywords []string       `json:"keywords"`
	Platform []string       `json:"platform"`
	Runtime  []string       `json:"runtime"`
	Guidance *card.Guidance `json:"guidance"`
}

// ParseEdit reads an edit from YAML, with the same limits as ParseGuidance.
func ParseEdit(data []byte) (*Edit, error) {
	m, err := parseYAML(data)
	if err != nil {
		return nil, err
	}
	var e Edit
	return &e, decodeInto(m, &e)
}

// Apply writes the edit's fields to the card. Guidance gets the source given,
// which must not be SourceRepo, and is refused if the repo publishes its own. An
// edit that fails a check changes nothing.
//
// Apply can't check keywords against the vocabulary; the caller must.
func (e *Edit) Apply(c *card.Card, source card.Source) error {
	with, err := clone(c)
	if err != nil {
		return err
	}
	if e.Summary != "" {
		with.Summary = e.Summary
	}
	if len(e.Keywords) > 0 {
		with.Keywords = slices.Clone(e.Keywords)
	}
	if len(e.Platform)+len(e.Runtime) > 0 && with.Tags == nil {
		with.Tags = &card.Tags{}
	}
	if len(e.Platform) > 0 {
		with.Tags.Platform = slices.Clone(e.Platform)
	}
	if len(e.Runtime) > 0 {
		with.Tags.Runtime = slices.Clone(e.Runtime)
	}
	if e.Guidance != nil {
		if source == card.SourceRepo {
			return errors.New("ingest: an edit can't claim to come from the repo")
		}
		if with.Guidance != nil && with.Guidance.Source == card.SourceRepo {
			return errors.New("ingest: the repo publishes its own guidance")
		}
		g := *e.Guidance
		g.Source = source
		with.Guidance = &g
	}
	if err := problemsError(append(with.Validate(), with.Check(card.Policy{Keywords: with.Keywords})...)); err != nil {
		return err
	}
	*c = *with
	return nil
}
