package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// systemConfig is where device management puts a company's config (spec 16.8).
const systemConfig = "/etc/otto/config.yaml"

const (
	companyPriority = 100
	publicSource    = "public"
)

// config is the part of config.yaml that changes the order of results (spec
// sections 16.6 and 16.8). Everything else in the file belongs to sync.
type config struct {
	Sources []struct {
		Name     string `yaml:"name"`
		Priority *int   `yaml:"priority"`
	} `yaml:"sources"`
	BuiltinsBeforePrivate *bool `yaml:"builtins_before_private"`
}

type ranking struct {
	priority      map[string]int
	builtinsFirst bool
}

// loadRanking reads the user's config, then the system's, which wins.
func loadRanking(home string) (ranking, error) {
	r := ranking{priority: map[string]int{}}
	for _, path := range []string{filepath.Join(home, "config.yaml"), systemConfig} {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return r, err
		}
		var c config
		if err := yaml.Unmarshal(data, &c); err != nil {
			return r, fmt.Errorf("%s: %w", path, err)
		}
		for _, s := range c.Sources {
			if s.Priority != nil {
				r.priority[s.Name] = *s.Priority
			}
		}
		if c.BuiltinsBeforePrivate != nil {
			r.builtinsFirst = *c.BuiltinsBeforePrivate
		}
	}
	return r, nil
}

func (r ranking) company(name string) int {
	if p, ok := r.priority[name]; ok {
		return p
	}
	return companyPriority
}
