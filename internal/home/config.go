package home

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// PublicSource is the name of the source of public datasets: the registry, or
	// a company's relay of it.
	PublicSource = "public"

	configFile      = "config.yaml"
	companyPriority = 100
)

// Source is a place datasets come from.
type Source struct {
	Name     string
	URL      string // https://..., or an absolute path
	Priority int
	Fallback string // another URL for the same datasets, "registry" or "none"
	Locked   bool   // from a locked system config; the user can't change it
}

// Subscription is a dataset to keep in sync.
type Subscription struct {
	Dataset string
	Source  string // a source's name, or "" for the usual one
	System  bool   // from the system config, so the user can't remove it
}

// Config is the user's config merged with the system's.
type Config struct {
	Sources               []Source
	Datasets              []Subscription
	BuiltinsBeforePrivate bool
	Warnings              []string

	dir, systemDir string
}

type fileConfig struct {
	Locked  bool `yaml:"locked"`
	Sources []struct {
		Name     string `yaml:"name"`
		URL      string `yaml:"url"`
		Priority *int   `yaml:"priority"`
		Fallback string `yaml:"fallback"`
	} `yaml:"sources"`
	Datasets              []subscriptionEntry `yaml:"datasets"`
	BuiltinsBeforePrivate *bool               `yaml:"builtins_before_private"`
}

// subscriptionEntry is `go-linux`, or `{ id: go-linux, source: acme }`.
type subscriptionEntry struct{ id, source string }

func (s *subscriptionEntry) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		s.id = n.Value
		return nil
	}
	var v struct {
		ID     string `yaml:"id"`
		Source string `yaml:"source"`
	}
	err := n.Decode(&v)
	s.id, s.source = v.ID, v.Source
	return err
}

var nameRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidName reports whether s can name a source or a dataset. Names become file
// names.
func ValidName(s string) bool { return len(s) <= 64 && nameRE.MatchString(s) }

// DefaultPriority is a source's priority when the config gives none.
func DefaultPriority(name string) int {
	if name == PublicSource {
		return 0
	}
	return companyPriority
}

// Load reads dir/config.yaml and systemDir/config.yaml. The user's settings win,
// except over a system config that says `locked: true`: then the user can add
// sources, but not change the system's.
//
// override is the value of OTTO_SOURCES: name=url pairs separated by commas or
// spaces. It replaces the user's sources, and the system's unless locked.
func Load(dir, systemDir, override string) (*Config, error) {
	user, err := readConfig(filepath.Join(dir, configFile))
	if err != nil {
		return nil, err
	}
	system, err := readConfig(filepath.Join(systemDir, configFile))
	if err != nil {
		return nil, err
	}
	c := &Config{dir: dir, systemDir: systemDir}
	merge := func(name, url string, priority *int, fallback string, locked bool) error {
		if !ValidName(name) {
			return fmt.Errorf("config: source name %q must be lowercase letters, digits and hyphens", name)
		}
		s := Source{Name: name, URL: url, Priority: DefaultPriority(name), Fallback: fallback, Locked: locked}
		if priority != nil {
			s.Priority = *priority
		}
		i := slices.IndexFunc(c.Sources, func(o Source) bool { return o.Name == name })
		switch {
		case i < 0:
			c.Sources = append(c.Sources, s)
		case c.Sources[i].Locked:
			c.Warnings = append(c.Warnings, fmt.Sprintf("the system config locks the source %s; the other definition of it was ignored", name))
		default:
			c.Sources[i] = s
		}
		return nil
	}
	if override == "" || system.Locked {
		for _, s := range system.Sources {
			if err := merge(s.Name, s.URL, s.Priority, s.Fallback, system.Locked); err != nil {
				return nil, err
			}
		}
	}
	if override == "" {
		for _, s := range user.Sources {
			if err := merge(s.Name, s.URL, s.Priority, s.Fallback, false); err != nil {
				return nil, err
			}
		}
	}
	for _, pair := range strings.FieldsFunc(override, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		name, url, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, errors.New("OTTO_SOURCES must hold name=url pairs separated by commas")
		}
		var priority *int // keep the configured one
		for _, s := range slices.Concat(system.Sources, user.Sources) {
			if s.Name == name && s.Priority != nil {
				priority = s.Priority
			}
		}
		if err := merge(name, url, priority, "", false); err != nil {
			return nil, err
		}
	}

	for _, f := range []*fileConfig{system, user} {
		for _, d := range f.Datasets {
			if !slices.ContainsFunc(c.Datasets, func(s Subscription) bool { return s.Dataset == d.id }) {
				c.Datasets = append(c.Datasets, Subscription{d.id, d.source, f == system})
			}
		}
	}
	first, second := system.BuiltinsBeforePrivate, user.BuiltinsBeforePrivate
	if second != nil && (first == nil || !system.Locked) {
		first = second
	}
	c.BuiltinsBeforePrivate = first != nil && *first
	return c, nil
}

func readConfig(path string) (*fileConfig, error) {
	var c fileConfig
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &c, nil
	} else if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

// Source returns the source with this name, or nil.
func (c *Config) Source(name string) *Source {
	for i := range c.Sources {
		if c.Sources[i].Name == name {
			return &c.Sources[i]
		}
	}
	return nil
}

// SourceOf returns the source a dataset comes from: the one its subscription
// names, else the public one, else the only one there is. It never tries several,
// so a dataset can't be taken over by another source.
func (c *Config) SourceOf(s Subscription) (*Source, error) {
	name := s.Source
	if name == "" {
		name = PublicSource
		if c.Source(name) == nil && len(c.Sources) == 1 {
			name = c.Sources[0].Name
		}
	}
	if src := c.Source(name); src != nil {
		return src, nil
	}
	return nil, fmt.Errorf("there is no source named %q", name)
}

// Priority returns the priority of a company's cards (spec section 16.6).
func (c *Config) Priority(company string) int {
	if s := c.Source(company); s != nil {
		return s.Priority
	}
	return DefaultPriority(company)
}

// PublicPriority returns the priority of public packages.
func (c *Config) PublicPriority() int {
	if s := c.Source(PublicSource); s != nil {
		return s.Priority
	}
	return 0
}

// AddSource adds a source to dir/config.yaml and keeps the rest of the file as
// it is, comments included.
func AddSource(dir string, s Source) error {
	return editConfig(dir, func(root *yaml.Node) error {
		return appendTo(root, "sources", struct {
			Name     string `yaml:"name"`
			URL      string `yaml:"url"`
			Priority int    `yaml:"priority"`
			Fallback string `yaml:"fallback,omitempty"`
		}{s.Name, s.URL, s.Priority, s.Fallback})
	})
}

// AddDataset subscribes to a dataset in dir/config.yaml.
func AddDataset(dir, dataset, source string) error {
	return editConfig(dir, func(root *yaml.Node) error {
		if source == "" {
			return appendTo(root, "datasets", dataset)
		}
		return appendTo(root, "datasets", map[string]string{"id": dataset, "source": source})
	})
}

// RemoveDataset removes a subscription from dir/config.yaml, if it is there.
func RemoveDataset(dir, dataset string) error {
	return editConfig(dir, func(root *yaml.Node) error {
		list := child(root, "datasets")
		if list == nil {
			return nil
		}
		list.Content = slices.DeleteFunc(list.Content, func(n *yaml.Node) bool {
			var e subscriptionEntry
			return e.UnmarshalYAML(n) == nil && e.id == dataset
		})
		return nil
	})
}

func editConfig(dir string, edit func(root *yaml.Node) error) error {
	path := filepath.Join(dir, configFile)
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s does not hold named settings", path)
	}
	if err := edit(doc.Content[0]); err != nil {
		return err
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	return WriteFile(path, out.Bytes())
}

func child(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func appendTo(root *yaml.Node, key string, value any) error {
	var item yaml.Node
	if err := item.Encode(value); err != nil {
		return err
	}
	list := child(root, key)
	if list == nil {
		list = &yaml.Node{}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, list)
	}
	if list.Kind == 0 || list.Tag == "!!null" {
		*list = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	}
	if list.Kind != yaml.SequenceNode {
		return fmt.Errorf("config: %s is not a list", key)
	}
	list.Content = append(list.Content, &item)
	return nil
}
