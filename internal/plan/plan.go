// Package plan reads, writes and checks a project's module plan,
// .otto/modules.yaml. See docs/registry-spec.md section 3.5.
//
// The plan belongs to the project. Nothing here sends it anywhere.
package plan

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

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/index"
)

// Path is where a project keeps its plan, relative to the project's root.
var Path = filepath.Join(".otto", "modules.yaml")

// Build is the choice of a project that writes a module itself.
const Build = "build"

// Statuses lists how far a module can be.
var Statuses = []string{"planned", "stubbed", "integrated"}

// ErrNoPlan means that the project has no plan.
var ErrNoPlan = errors.New("the project has no plan")

const maxFile = 1 << 20

// Plan is the contents of .otto/modules.yaml. Fields it doesn't list are ignored.
type Plan struct {
	Blueprint string            `yaml:"blueprint" json:"blueprint,omitempty"`
	Lang      stringList        `yaml:"lang,flow" json:"lang,omitempty"`
	Targets   map[string]string `yaml:"targets,flow" json:"targets,omitempty"` // platform to minimum version, or "any"
	Modules   []Module          `yaml:"modules" json:"modules"`
}

// Module is one module of a plan.
type Module struct {
	Module    string     `yaml:"module" json:"module"`
	Stage     string     `yaml:"stage" json:"stage,omitempty"`
	Optional  bool       `yaml:"optional,omitempty" json:"optional,omitempty"`
	Interface string     `yaml:"interface" json:"interface,omitempty"`
	DependsOn stringList `yaml:"depends_on,flow,omitempty" json:"depends_on,omitempty"`
	Choice    string     `yaml:"choice" json:"choice,omitempty"`
	Reason    string     `yaml:"reason" json:"reason,omitempty"`
	Status    string     `yaml:"status" json:"status,omitempty"`
}

// stringList also accepts a single value: `lang: go`.
type stringList []string

func (l *stringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if n.Tag != "!!null" && n.Value != "" {
			*l = stringList{n.Value}
		}
		return nil
	}
	return n.Decode((*[]string)(l))
}

// Find looks for a plan in dir and its parents, up to the root of the
// repository, and returns the project's root directory.
func Find(dir string) (root string, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, Path)); err == nil && info.Mode().IsRegular() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil || parent == dir {
			return "", ErrNoPlan
		}
		dir = parent
	}
}

// Read reads the plan of the project at root.
func Read(root string) (*Plan, error) {
	path := filepath.Join(root, Path)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxFile {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, maxFile)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Plan
	if err := yaml.Unmarshal(data, &p); err != nil {
		// The parser's message can quote the file, and callers print errors as
		// their own words.
		where := ""
		if m := lineRE.FindString(err.Error()); m != "" {
			where = "; see " + m
		}
		return nil, fmt.Errorf("%s is not a valid plan%s", path, where)
	}
	return &p, nil
}

var lineRE = regexp.MustCompile(`\bline [0-9]+`)

// New makes a plan from a blueprint, for the project to complete.
func New(b index.Blueprint, lang []string, targets map[string]string) *Plan {
	p := &Plan{Blueprint: b.ID, Lang: stringList{}, Targets: map[string]string{}}
	p.Lang = append(p.Lang, lang...)
	for k, v := range targets {
		p.Targets[k] = v
	}
	for _, m := range b.Modules {
		p.Modules = append(p.Modules, Module{
			Module: m.Module, Stage: m.Stage, Optional: m.Optional, DependsOn: m.DependsOn,
			Interface: "docs/modules/" + m.Module + ".md", Status: Statuses[0],
		})
	}
	return p
}

const header = `# The project's module plan. Complete it, then run the plan check.
#
# lang     the project's languages, such as [go]
# targets  minimum versions, such as { macos: 14, linux: any }
# choice   a package or built-in id, or "build" for the project's own code
# reason   why this choice fits
# status   planned, stubbed or integrated
#
# Delete optional modules the project doesn't need.
`

// Write creates the plan of the project at root. It never replaces one, and never
// follows a link out of the project.
func (p *Plan) Write(root string) (path string, err error) {
	var buf bytes.Buffer
	buf.WriteString(header)
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(p); err != nil {
		return "", err
	}
	path = filepath.Join(root, Path)
	dir, err := os.OpenRoot(root)
	if err != nil {
		return path, err
	}
	defer dir.Close()
	if err := dir.MkdirAll(filepath.Dir(Path), 0o755); err != nil {
		return path, err
	}
	f, err := dir.OpenFile(Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return path, err
	}
	_, err = f.Write(buf.Bytes())
	return path, errors.Join(err, f.Close())
}

// Finding is one thing the check has to say. Module is "" for the whole plan.
type Finding struct {
	Module  string `json:"module,omitempty"`
	Message string `json:"message"`
}

// Result is the outcome of a check.
type Result struct {
	OK         bool      `json:"ok"`
	Problems   []Finding `json:"problems"`
	Warnings   []Finding `json:"warnings"`
	NotChecked []string  `json:"not_checked"` // rules that had nothing to go by
}

// Catalogue is what a check needs from the index.
type Catalogue interface {
	Get(id string) (*index.Row, error)
	Blueprints() ([]index.Blueprint, error)
}

// Check tests the plan of the project at root against the rules of spec section
// 3.5. It checks the plan, not whether the code follows it. The error is only
// for a failure to read.
func (p *Plan) Check(root string, cat Catalogue) (*Result, error) {
	r := &Result{Problems: []Finding{}, Warnings: []Finding{}, NotChecked: []string{}}
	problem := func(m, format string, args ...any) {
		r.Problems = append(r.Problems, Finding{m, fmt.Sprintf(format, args...)})
	}
	warning := func(m, format string, args ...any) {
		r.Warnings = append(r.Warnings, Finding{m, fmt.Sprintf(format, args...)})
	}

	if len(p.Modules) == 0 {
		problem("", "the plan has no modules")
	}
	byName := map[string]*Module{}
	for i := range p.Modules {
		m := &p.Modules[i]
		switch {
		case m.Module == "":
			problem("", "entry %d has no module name", i+1)
		case byName[m.Module] != nil:
			problem(m.Module, "is listed twice")
		default:
			byName[m.Module] = m
		}
	}

	optional := map[string]bool{}
	if p.Blueprint == "" {
		r.NotChecked = append(r.NotChecked, "modules the blueprint requires: the plan names no blueprint")
	} else {
		list, err := cat.Blueprints()
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(list, func(b index.Blueprint) bool { return b.ID == p.Blueprint })
		if i < 0 {
			problem("", "the blueprint %q is not in the index", p.Blueprint)
		} else {
			for _, m := range list[i].Modules {
				optional[m.Module] = m.Optional
				if byName[m.Module] == nil && !m.Optional {
					problem(m.Module, "is required by the blueprint and missing from the plan")
				}
			}
		}
	}
	if len(p.Lang) == 0 {
		r.NotChecked = append(r.NotChecked, "language support: the plan has no lang")
	}
	if len(p.Targets) == 0 {
		r.NotChecked = append(r.NotChecked, "platform support: the plan has no targets")
	}
	r.NotChecked = append(r.NotChecked, "advisories: this version does not sync them")

	for i := range p.Modules {
		m := &p.Modules[i]
		if m.Module == "" {
			continue
		}
		if !slices.Contains(index.Stages, m.Stage) {
			problem(m.Module, "stage must be one of %s", strings.Join(index.Stages, ", "))
		}
		if m.Status != "" && !slices.Contains(Statuses, m.Status) {
			problem(m.Module, "status must be one of %s", strings.Join(Statuses, ", "))
		}
		for _, d := range m.DependsOn {
			if byName[d] == nil {
				problem(m.Module, "depends on %q, which is not in the plan", d)
			}
		}
		if m.Choice == "" && (m.Optional || optional[m.Module]) {
			warning(m.Module, "is optional and has no choice yet; choose or delete it")
			continue
		}
		if m.Choice == "" {
			problem(m.Module, "has no choice")
		}
		if strings.TrimSpace(m.Reason) == "" {
			problem(m.Module, "has no reason for its choice")
		}
		checkInterface(root, m, problem)
		if m.Choice != "" && m.Choice != Build {
			if err := p.checkChoice(m, cat, problem, warning); err != nil {
				return nil, err
			}
		}
	}
	if cycle := findCycle(p.Modules, byName); cycle != nil {
		problem(cycle[0], "depends on itself: %s", strings.Join(cycle, " -> "))
	}
	r.OK = len(r.Problems) == 0
	return r, nil
}

func checkInterface(root string, m *Module, problem func(m, format string, args ...any)) {
	switch {
	case m.Interface == "":
		problem(m.Module, "names no interface file")
	case !filepath.IsLocal(filepath.FromSlash(m.Interface)):
		problem(m.Module, "interface must be a path inside the project")
	default:
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(m.Interface)))
		if errors.Is(err, fs.ErrNotExist) {
			problem(m.Module, "the interface file %q does not exist", m.Interface)
		} else if err != nil || !info.Mode().IsRegular() {
			problem(m.Module, "the interface file %q can't be read", m.Interface)
		}
	}
}

func (p *Plan) checkChoice(m *Module, cat Catalogue, problem, warning func(m, format string, args ...any)) error {
	if _, err := card.ParseID(m.Choice); err != nil {
		problem(m.Module, "the choice %q is neither a package id nor %q", m.Choice, Build)
		return nil
	}
	row, err := cat.Get(m.Choice)
	if err != nil {
		return err
	}
	if row == nil {
		problem(m.Module, "%s has no card in the index", m.Choice)
		return nil
	}
	if row.Status != string(card.StatusActive) {
		problem(m.Module, "%s is %s", m.Choice, row.Status)
	}
	if row.Stage == string(card.StageIncubating) {
		warning(m.Module, "%s is incubating; ask before depending on it", m.Choice)
	}
	if row.ReplacedBy != "" {
		warning(m.Module, "the company fork %s replaces %s", row.ReplacedBy, m.Choice)
	}
	if len(p.Lang) > 0 && !slices.ContainsFunc(p.Lang, func(l string) bool { return slices.Contains(row.Lang, strings.ToLower(l)) }) {
		problem(m.Module, "%s has no support listed for %s", m.Choice, strings.Join(p.Lang, " or "))
	}
	platforms := make([]string, 0, len(p.Targets))
	for t := range p.Targets {
		platforms = append(platforms, t)
	}
	slices.Sort(platforms)
	for _, t := range platforms {
		a, listed := row.Availability[strings.ToLower(t)]
		switch {
		case listed && !index.Available(a, p.Targets[t]):
			problem(m.Module, "%s is not available on %s %s", m.Choice, t, p.Targets[t])
		case !listed && !slices.Contains(row.Platform, strings.ToLower(t)):
			problem(m.Module, "%s has no support listed for %s", m.Choice, t)
		}
	}
	return nil
}

// findCycle returns the names along one dependency cycle, ending where it starts.
func findCycle(modules []Module, byName map[string]*Module) []string {
	const visiting, done = 1, 2
	state := map[string]int{}
	var path []string
	var visit func(name string) []string
	visit = func(name string) []string {
		if state[name] == visiting {
			return append(slices.Clone(path[slices.Index(path, name):]), name)
		}
		if state[name] == done || byName[name] == nil {
			return nil
		}
		state[name] = visiting
		path = append(path, name)
		for _, d := range byName[name].DependsOn {
			if c := visit(d); c != nil {
				return c
			}
		}
		path = path[:len(path)-1]
		state[name] = done
		return nil
	}
	for _, m := range modules {
		if c := visit(m.Module); c != nil {
			return c
		}
	}
	return nil
}
