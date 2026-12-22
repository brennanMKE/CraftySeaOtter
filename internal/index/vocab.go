package index

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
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

type vocabulary struct {
	keywords   []Keyword
	modules    []Module
	blueprints []Blueprint

	// source holds the source of each name, by kind and name: "keyword auth". A
	// synonym counts as a name too.
	source map[string]string
	// defined holds each keyword as its dataset wrote it, to compare others with.
	defined map[string]Keyword
}

// claim records who defined a name. It returns false if another source has it.
func (v *vocabulary) claim(kind, name, source string) bool {
	if v.source == nil {
		v.source = map[string]string{}
	}
	key := kind + " " + name
	if have, ok := v.source[key]; ok {
		return have == source
	}
	v.source[key] = source
	return true
}

const maxVocabFile = 1 << 20

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_.+#-]*$`)

// ValidName reports whether s has the form of a keyword, module or blueprint name.
func ValidName(s string) bool { return len(s) <= 100 && nameRE.MatchString(s) }

// entries reads the list under key in a vocabulary file. It accepts a bare list
// too, and ignores every key it doesn't know, so an older client can read a
// newer file. A file that isn't there has no entries.
func entries(path, key string) ([]yamlMap, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if info.Size() > maxVocabFile {
		return nil, fmt.Errorf("%s: larger than %d bytes", path, maxVocabFile)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	list := doc.Content[0]
	if list.Kind == yaml.MappingNode {
		list = yamlMap{list}.get(key)
	}
	if list == nil || list.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s: has no list of %s", path, key)
	}
	var out []yamlMap
	for _, n := range list.Content {
		if n.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s:%d: expected an entry with named fields", path, n.Line)
		}
		out = append(out, yamlMap{n})
	}
	return out, nil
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

// NormalizeName puts a keyword, synonym or module name as people type it into
// the vocabulary's form: lowercase, with hyphens for spaces and underscores.
func NormalizeName(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r == ' ' || r == '_' || r == '\t'
	}), "-")
}

// add merges one dataset's vocabulary files. The first dataset to define a name
// wins; a different definition in a later one is reported. Public datasets must come
// first: a company's source may add names, but not change what a public one means.
// That includes the public synonyms.
func (v *vocabulary) add(dir, dataset, source string, warn func(string, ...any)) error {
	if v.defined == nil {
		v.defined = map[string]Keyword{}
	}
	conflict := func(what, name string) { warn("dataset %s defines %s %s differently; ignored", dataset, what, name) }

	list, err := entries(dir+"/keywords.yaml", "keywords")
	if err != nil {
		return err
	}
	for _, e := range list {
		k := Keyword{Keyword: e.text("keyword"), Parent: e.text("parent"), Meaning: e.text("meaning")}
		if !ValidName(k.Keyword) || k.Parent != "" && !ValidName(k.Parent) {
			warn("dataset %s has a keyword with an invalid name; ignored", dataset)
			continue
		}
		for _, s := range e.list("synonyms") {
			if s = NormalizeName(s); s != "" {
				k.Synonyms = append(k.Synonyms, s)
			}
		}
		if o, ok := v.defined[k.Keyword]; ok {
			if !reflect.DeepEqual(o, k) {
				conflict("keyword", k.Keyword)
			}
			continue
		}
		if !v.claim("keyword", k.Keyword, source) {
			conflict("keyword", k.Keyword) // it is another source's synonym
			continue
		}
		v.defined[k.Keyword] = k
		k.Synonyms = slices.DeleteFunc(slices.Clone(k.Synonyms), func(s string) bool {
			if v.claim("keyword", s, source) {
				return false
			}
			if ValidName(s) {
				conflict("synonym", s)
			}
			return true
		})
		v.keywords = append(v.keywords, k)
	}

	if list, err = entries(dir+"/modules.yaml", "modules"); err != nil {
		return err
	}
	for _, e := range list {
		m := Module{
			Module: e.text("module"), Job: e.text("job"), NotResponsibleFor: e.list("not_responsible_for"),
			Interface: e.list("interface"), Keywords: e.list("keywords"), Builtins: e.lists("builtins"),
		}
		if !ValidName(m.Module) {
			warn("dataset %s has a module with an invalid name; ignored", dataset)
			continue
		}
		if i := slices.IndexFunc(v.modules, func(o Module) bool { return o.Module == m.Module }); i < 0 {
			v.modules = append(v.modules, m)
		} else if !reflect.DeepEqual(v.modules[i], m) {
			conflict("module", m.Module)
		}
	}

	if list, err = entries(dir+"/blueprints.yaml", "blueprints"); err != nil {
		return err
	}
	for _, e := range list {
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
			warn("dataset %s has a blueprint with an invalid name or stage; ignored", dataset)
			continue
		}
		if i := slices.IndexFunc(v.blueprints, func(o Blueprint) bool { return o.ID == b.ID }); i < 0 {
			v.blueprints = append(v.blueprints, b)
		} else if !reflect.DeepEqual(v.blueprints[i], b) {
			conflict("blueprint", b.ID)
		}
	}
	return nil
}

// ancestors returns a keyword and its parents, nearest first.
func (v *vocabulary) ancestors(keyword string) []string {
	out := []string{keyword}
	for {
		i := slices.IndexFunc(v.keywords, func(k Keyword) bool { return k.Keyword == out[len(out)-1] })
		if i < 0 || v.keywords[i].Parent == "" || slices.Contains(out, v.keywords[i].Parent) {
			return out
		}
		out = append(out, v.keywords[i].Parent)
	}
}
