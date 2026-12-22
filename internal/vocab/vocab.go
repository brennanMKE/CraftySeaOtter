// Package vocab reads the vocabulary files that datasets carry: keywords.yaml,
// modules.yaml and blueprints.yaml (docs/registry-spec.md sections 3.1, 3.3 and 3.5).
// The client reads them when it builds its index, and package dataset checks them
// when a dataset is built.
package vocab

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Keyword is one entry of the controlled vocabulary (spec section 3.1).
type Keyword struct {
	Keyword  string   `json:"keyword"`
	Parent   string   `json:"parent,omitempty"`
	Meaning  string   `json:"meaning,omitempty"`
	Synonyms []string `json:"synonyms,omitempty"`
}

// Module is one entry of the module catalogue (spec section 3.3).
type Module struct {
	Module            string              `json:"module"`
	Job               string              `json:"job,omitempty"`
	NotResponsibleFor []string            `json:"not_responsible_for,omitempty"`
	Interface         []string            `json:"interface,omitempty"`
	Keywords          []string            `json:"keywords,omitempty"`
	Builtins          map[string][]string `json:"builtins,omitempty"` // by platform, vendor or language
}

// Blueprint is a recommended architecture (spec section 3.5).
type Blueprint struct {
	ID        string            `json:"id"`
	Title     string            `json:"title,omitempty"`
	UseWhen   []string          `json:"use_when,omitempty"`
	AvoidWhen []string          `json:"avoid_when,omitempty"`
	Modules   []BlueprintModule `json:"modules,omitempty"`
}

// BlueprintModule is one module of a blueprint.
type BlueprintModule struct {
	Module    string   `json:"module"`
	Stage     string   `json:"stage,omitempty"`
	Optional  bool     `json:"optional,omitempty"`
	DependsOn []string `json:"depends_on,omitempty"`
}

// Stages lists the build stages in order.
var Stages = []string{"foundation", "frame", "systems", "enclosure", "fixtures"}

// MaxFile is the size limit of one file.
const MaxFile = 1 << 20

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_.+#-]*$`)

// ValidName reports whether s has the form of a keyword, module or blueprint name.
func ValidName(s string) bool { return len(s) <= 100 && nameRE.MatchString(s) }

// NormalizeName puts a keyword, synonym or module name as people type it into
// the vocabulary's form: lowercase, with hyphens for spaces and underscores.
func NormalizeName(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r == ' ' || r == '_' || r == '\t'
	}), "-")
}

// entries reads the list under key. It accepts a bare list too, and ignores every
// key it doesn't know, so an older client can read a newer file. An empty file, or
// one with only its schema number, has no entries. Errors never quote the file, since callers print them as their own
// words.
func entries(data []byte, key string) ([]yamlMap, error) {
	if len(data) > MaxFile {
		return nil, fmt.Errorf("it is larger than %d bytes", MaxFile)
	}
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil {
		return nil, errors.New("it can't be parsed as YAML")
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	list := doc.Content[0]
	if list.Kind == yaml.MappingNode {
		m := yamlMap{list}
		if len(list.Content) == 2 && m.get("schema") != nil {
			return nil, nil // a header and nothing else; any other key could be a typo
		}
		list = m.get(key)
	}
	if list == nil || list.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("it has no list of %s", key)
	}
	var out []yamlMap
	for _, n := range list.Content {
		if n.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("line %d is not an entry with named fields", n.Line)
		}
		out = append(out, yamlMap{n})
	}
	return out, nil
}

// Keywords reads keywords.yaml. invalid holds the lines of entries without a valid
// name, which are left out.
func Keywords(data []byte) (list []Keyword, invalid []int, err error) {
	found, err := entries(data, "keywords")
	for _, e := range found {
		k := Keyword{Keyword: e.text("keyword"), Parent: e.text("parent"), Meaning: e.text("meaning")}
		if !ValidName(k.Keyword) || k.Parent != "" && !ValidName(k.Parent) {
			invalid = append(invalid, e.n.Line)
			continue
		}
		for _, s := range e.list("synonyms") {
			if s = NormalizeName(s); s != "" {
				k.Synonyms = append(k.Synonyms, s)
			}
		}
		list = append(list, k)
	}
	return list, invalid, err
}

// Modules reads modules.yaml, like Keywords.
func Modules(data []byte) (list []Module, invalid []int, err error) {
	found, err := entries(data, "modules")
	for _, e := range found {
		m := Module{
			Module: e.text("module"), Job: e.text("job"), NotResponsibleFor: e.list("not_responsible_for"),
			Interface: e.list("interface"), Keywords: e.list("keywords"), Builtins: e.lists("builtins"),
		}
		if !ValidName(m.Module) {
			invalid = append(invalid, e.n.Line)
			continue
		}
		list = append(list, m)
	}
	return list, invalid, err
}

// Blueprints reads blueprints.yaml, like Keywords. An entry that names a module or a
// stage wrongly is invalid too.
func Blueprints(data []byte) (list []Blueprint, invalid []int, err error) {
	found, err := entries(data, "blueprints")
	for _, e := range found {
		b := Blueprint{ID: e.text("id"), Title: e.text("title"), UseWhen: e.list("use_when"), AvoidWhen: e.list("avoid_when")}
		ok := ValidName(b.ID)
		if n := e.get("modules"); n != nil && n.Kind == yaml.SequenceNode {
			for _, c := range n.Content {
				if c.Kind != yaml.MappingNode {
					ok = false
					continue
				}
				f := yamlMap{c}
				m := BlueprintModule{Module: f.text("module"), Stage: f.text("stage"), Optional: f.text("optional") == "true", DependsOn: f.list("depends_on")}
				ok = ok && ValidName(m.Module) && slices.Contains(Stages, m.Stage) && !slices.ContainsFunc(m.DependsOn, func(s string) bool { return !ValidName(s) })
				b.Modules = append(b.Modules, m)
			}
		}
		if !ok {
			invalid = append(invalid, e.n.Line)
			continue
		}
		list = append(list, b)
	}
	return list, invalid, err
}

// Check refuses a file that a client would refuse, or would read only in part. Any
// other file name passes.
func Check(file string, data []byte) error {
	var invalid []int
	var err error
	switch file {
	case "keywords.yaml":
		_, invalid, err = Keywords(data)
	case "modules.yaml":
		_, invalid, err = Modules(data)
	case "blueprints.yaml":
		_, invalid, err = Blueprints(data)
	}
	if err == nil && len(invalid) > 0 {
		err = fmt.Errorf("line %d has an invalid name or stage", invalid[0])
	}
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

// yamlMap reads fields leniently: a missing field or one of another type is empty.
// Aliases are not followed, so a small file can't expand to a large one.
type yamlMap struct{ n *yaml.Node }

func (m yamlMap) get(key string) *yaml.Node {
	for i := 0; i+1 < len(m.n.Content); i += 2 {
		if m.n.Content[i].Value == key {
			return m.n.Content[i+1]
		}
	}
	return nil
}

func (m yamlMap) text(key string) string {
	if n := m.get(key); n != nil && n.Kind == yaml.ScalarNode && n.Tag != "!!null" {
		return n.Value
	}
	return ""
}

func (m yamlMap) list(key string) []string { return nodeList(m.get(key)) }

func nodeList(n *yaml.Node) []string {
	if n == nil {
		return nil
	}
	var out []string
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Value != "" && n.Tag != "!!null" {
			out = append(out, n.Value)
		}
	case yaml.SequenceNode:
		for _, c := range n.Content {
			if c.Kind == yaml.ScalarNode {
				out = append(out, c.Value)
			}
		}
	}
	return out
}

func (m yamlMap) lists(key string) map[string][]string {
	n := m.get(key)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	out := map[string][]string{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		out[n.Content[i].Value] = nodeList(n.Content[i+1])
	}
	return out
}
