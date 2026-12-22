package home

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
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
	Name string
	// Prefix is the company prefix of the ids that the source may supply, and of
	// its datasets. It is "" for the public source only, which supplies the ids
	// without one and the built-in cards (spec section 16.6).
	Prefix   string
	URL      string // https://..., or an absolute path
	Priority int
	Fallback string // another URL for the same datasets, "registry" or "none"
	Locked   bool   // from a locked system config; the user can't change it
	// Unsigned says that the source's manifests have no signature. Only the config
	// can say so (spec section 16.5). The public source always needs a key.
	Unsigned bool
	// GitHosts are the places where the company's repos and modules may be, as
	// ParseGitHosts returns them. An unsigned source needs at least one. For a signed
	// one, none means no limit. Only the config can say so.
	GitHosts []string
}

// Owns reports whether the source may supply the ids and datasets of a company,
// or the public ones if company is "".
func (s *Source) Owns(company string) bool { return s.Prefix == company }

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
		Name     string    `yaml:"name"`
		Prefix   string    `yaml:"prefix"`
		URL      string    `yaml:"url"`
		Priority *int      `yaml:"priority"`
		Fallback string    `yaml:"fallback"`
		Unsigned bool      `yaml:"unsigned"`
		GitHosts yaml.Node `yaml:"git_hosts"`
	} `yaml:"sources"`
	Datasets              []subscriptionEntry `yaml:"datasets"`
	BuiltinsBeforePrivate *bool               `yaml:"builtins_before_private"`

	// In the spec, but not used by this version.
	Surveys  any `yaml:"surveys"`
	Schedule any `yaml:"schedule"`
	Policy   any `yaml:"policy"`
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

// ValidName reports whether s has the form of a source's name or prefix. Names
// become file names.
func ValidName(s string) bool { return len(s) <= 64 && nameRE.MatchString(s) }

// reserved holds the words that results show as a source, and the prefixes of
// built-in ids. No company's source can use one.
var reserved = []string{PublicSource, "builtin", "local", "platform", "stdlib"}

// SourcePrefix checks a source's name and prefix, and returns the prefix it gets.
// An empty prefix means the name.
func SourcePrefix(name, prefix string) (string, error) {
	switch {
	case !ValidName(name):
		return "", fmt.Errorf("source name %q must be lowercase letters, digits and hyphens", name)
	case name == PublicSource && prefix != "":
		return "", errors.New("the source public has no prefix; it supplies the ids without one")
	case name == PublicSource:
		return "", nil
	case prefix == "":
		prefix = name
	}
	if !ValidName(prefix) {
		return "", fmt.Errorf("prefix %q must be lowercase letters, digits and hyphens", prefix)
	}
	for _, w := range []string{name, prefix} {
		if slices.Contains(reserved, w) {
			return "", fmt.Errorf("%q is reserved, so a company's source can't use it as its name or prefix", w)
		}
	}
	return prefix, nil
}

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
	if user.Policy != nil || system.Policy != nil {
		c.Warnings = append(c.Warnings, "this version of otto doesn't apply `policy` from the config; blocked packages are still listed")
	}
	merge := func(name, prefix, url string, priority *int, fallback string, unsigned bool, hosts *yaml.Node, locked bool) error {
		prefix, err := SourcePrefix(name, prefix)
		if err != nil {
			return fmt.Errorf("config: %w", err)
		}
		if name == PublicSource && unsigned {
			return errors.New("config: the source public always needs a key; it can't be unsigned")
		}
		places, err := gitHosts(hosts)
		if err == nil && name == PublicSource && len(places) > 0 {
			err = errors.New("git_hosts is for a company's source; public ids name no host")
		}
		if err != nil {
			return fmt.Errorf("config: the source %s: %w", name, err)
		}
		s := Source{Unsigned: unsigned, GitHosts: places, Name: name, Prefix: prefix, URL: url, Priority: DefaultPriority(name), Fallback: fallback, Locked: locked}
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
			if err := merge(s.Name, s.Prefix, s.URL, s.Priority, s.Fallback, s.Unsigned, &s.GitHosts, system.Locked); err != nil {
				return nil, err
			}
		}
	}
	if override == "" {
		for _, s := range user.Sources {
			if err := merge(s.Name, s.Prefix, s.URL, s.Priority, s.Fallback, s.Unsigned, &s.GitHosts, false); err != nil {
				return nil, err
			}
		}
	}
	for _, pair := range strings.FieldsFunc(override, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		name, url, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, errors.New("OTTO_SOURCES must hold name=url pairs separated by commas")
		}
		var priority *int // keep the configured one, the prefix, the choice to be unsigned and the git hosts
		prefix, unsigned, hosts := "", false, &yaml.Node{}
		for _, s := range slices.Concat(system.Sources, user.Sources) {
			if s.Name != name {
				continue
			}
			if s.Priority != nil {
				priority = s.Priority
			}
			if s.Prefix != "" {
				prefix = s.Prefix
			}
			unsigned, hosts = s.Unsigned, &s.GitHosts // of the definition that would win
		}
		if err := merge(name, prefix, url, priority, "", unsigned, hosts, false); err != nil {
			return nil, err
		}
	}
	if err := c.separate(); err != nil {
		return nil, err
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

// separate makes sure that no two sources share a prefix, or use each other's as a
// name. A source that conflicts with a locked one is dropped; other conflicts are
// errors, since nothing says which source is right.
func (c *Config) separate() error {
	conflict := func(a, b Source) bool {
		return a.Prefix == b.Prefix || a.Name == b.Prefix || a.Prefix == b.Name
	}
	for i := 0; i < len(c.Sources); i++ {
		s := c.Sources[i]
		for _, o := range c.Sources {
			if o.Name == s.Name || !conflict(s, o) {
				continue
			}
			if s.Locked == o.Locked {
				return fmt.Errorf("config: the sources %s and %s claim the same prefix; give each its own with `prefix:`", o.Name, s.Name)
			}
			if o.Locked {
				c.Warnings = append(c.Warnings, fmt.Sprintf("the source %s claims the prefix of %s, which the system config locks; %[1]s was ignored", s.Name, o.Name))
				c.Sources = slices.Delete(c.Sources, i, i+1)
				i--
				break
			}
		}
	}
	return nil
}

func readConfig(path string) (*fileConfig, error) {
	var c fileConfig
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &c, nil
	} else if err != nil {
		return nil, err
	}
	// A misspelled key is an error: ignoring git_host for git_hosts would drop a
	// limit that the person thinks is there.
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && err != io.EOF {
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

// Supplier returns the source that may supply a company's ids and datasets, or the
// public ones if company is "". It returns nil if there is none.
func (c *Config) Supplier(company string) *Source {
	for i := range c.Sources {
		if c.Sources[i].Owns(company) {
			return &c.Sources[i]
		}
	}
	return nil
}

// SourceOf returns the source a dataset comes from. The dataset's id decides it: a
// company's prefix belongs to one source, and an id without one to the source
// public. A subscription that names another source is an error. So one source can't
// take over another's dataset.
func (c *Config) SourceOf(s Subscription) (*Source, error) {
	company, _, err := dataset.ParseID(s.Dataset)
	if err != nil {
		return nil, fmt.Errorf("%q is not a dataset id", s.Dataset)
	}
	src := c.Supplier(company)
	switch {
	case s.Source != "" && c.Source(s.Source) == nil:
		return nil, fmt.Errorf("there is no source named %q", s.Source)
	case s.Source != "" && (src == nil || src.Name != s.Source):
		may := "only datasets without a slash"
		if p := c.Source(s.Source).Prefix; p != "" {
			may = "only datasets that start with " + p + "/"
		}
		return nil, fmt.Errorf("the source %s can't supply %s; it supplies %s", s.Source, s.Dataset, may)
	case src == nil && company == "":
		return nil, fmt.Errorf("%s is a public dataset, and there is no source named %s", s.Dataset, PublicSource)
	case src == nil:
		return nil, fmt.Errorf("no source has the prefix %s", company)
	}
	return src, nil
}

// InstalledSource returns the source that an installed dataset came from. The
// config says which source that must be, and a key trusted for it today must have
// signed the installed manifest. If the config says that the source is unsigned, the
// manifest must be unsigned and the last one that state.json says came from it. So data that was synced from another source, or
// before the config changed, doesn't get the rights of the source named now.
func (c *Config) InstalledSource(id string) (*Source, error) {
	i := slices.IndexFunc(c.Datasets, func(s Subscription) bool { return s.Dataset == id })
	if i < 0 {
		s, err := c.installedSource(Subscription{Dataset: id})
		if err != nil {
			err = fmt.Errorf("%w; nothing subscribes to it, so it can be removed", err)
		}
		return s, err
	}
	return c.installedSource(c.Datasets[i])
}

func (c *Config) installedSource(sub Subscription) (*Source, error) {
	src, err := c.SourceOf(sub)
	if err != nil {
		return nil, err
	}
	keys, err := c.Trust(src)
	if err != nil {
		return nil, err
	}
	if src.Unsigned {
		m, err := dataset.InstalledUnsignedManifest(c.dir, sub.Dataset)
		if err != nil {
			return nil, fmt.Errorf("its data did not come from the source %s as an unsigned one; sync it again", src.Name)
		}
		state, err := ReadState(c.dir)
		if err != nil {
			return nil, err
		}
		if a := state.Datasets[src.Name][sub.Dataset]; !a.Unsigned || a.Serial != m.Serial {
			return nil, fmt.Errorf("its data did not come from the source %s; sync it again", src.Name)
		}
		return src, nil
	}
	if _, err := dataset.InstalledManifest(c.dir, sub.Dataset, keys); err != nil {
		return nil, fmt.Errorf("its data is not signed by a key trusted for the source %s; sync it again", src.Name)
	}
	return src, nil
}

// Priority returns the priority of the cards with a company's prefix (spec section
// 16.6).
func (c *Config) Priority(company string) int {
	if s := c.Supplier(company); s != nil {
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
	prefix := s.Prefix
	if prefix == s.Name {
		prefix = "" // the default
	}
	return editConfig(dir, func(root *yaml.Node) error {
		return appendTo(root, "sources", struct {
			Name     string   `yaml:"name"`
			Prefix   string   `yaml:"prefix,omitempty"`
			URL      string   `yaml:"url"`
			Priority int      `yaml:"priority"`
			Fallback string   `yaml:"fallback,omitempty"`
			Unsigned bool     `yaml:"unsigned,omitempty"`
			GitHosts []string `yaml:"git_hosts,omitempty"`
		}{s.Name, prefix, s.URL, s.Priority, s.Fallback, s.Unsigned, s.GitHosts})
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
