// Package skill checks that the agent skill matches the otto command.
package skill

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/brennanMKE/CraftySeaOtter/card"
	"github.com/brennanMKE/CraftySeaOtter/internal/index/indextest"
)

// The comment that starts the section on commands the CLI may not have yet.
const pendingMark = "<!-- otto:pending"

const maxLines = 120

var (
	fenceRE  = regexp.MustCompile("(?ms)^ *```[a-z]*\n(.*?)^ *```")
	inlineRE = regexp.MustCompile("`(otto [^`\n]+)`")
	linkRE   = regexp.MustCompile(`\]\(([^)#:]+)\)`)
	// The value in a flag shown on its own, such as `--builtin only`.
	flagRE = regexp.MustCompile("`(--[a-z][^`\n]*)`")
)

// commands returns every otto command shown in text.
func commands(text string) []string {
	var out []string
	for _, m := range fenceRE.FindAllStringSubmatch(text, -1) {
		for l := range strings.Lines(m[1]) {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "otto ") {
				out = append(out, l)
			}
		}
	}
	for _, m := range inlineRE.FindAllStringSubmatch(fenceRE.ReplaceAllString(text, ""), -1) {
		out = append(out, m[1])
	}
	return out
}

type otto struct{ bin, home, dir string }

func (o otto) run(t *testing.T, args ...string) (output string, code int) {
	t.Helper()
	cmd := exec.Command(o.bin, args...)
	cmd.Dir = o.dir
	cmd.Env = append(os.Environ(), "OTTO_HOME="+o.home)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

// setup builds otto and an index of the cards and vocabulary in the ledger.
func setup(t *testing.T) otto {
	t.Helper()
	tmp := t.TempDir()
	o := otto{bin: filepath.Join(tmp, "otto"), home: filepath.Join(tmp, "home"), dir: filepath.Join(tmp, "project")}
	if err := os.Mkdir(o.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", o.bin, "../cmd/otto").CombinedOutput(); err != nil {
		t.Fatalf("building otto: %v\n%s", err, out)
	}
	var cards []*card.Card
	for _, root := range []string{"../ledger/builtin", "../ledger/cards"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(path) != ".json" {
				return err
			}
			var c card.Card
			if err := json.Unmarshal([]byte(read(t, path)), &c); err != nil {
				return err
			}
			cards = append(cards, &c)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	indextest.Write(t, o.home, "all", indextest.Dataset{Cards: cards, NoVocab: true})
	for _, name := range []string{"keywords.yaml", "modules.yaml", "blueprints.yaml"} {
		data := read(t, filepath.Join("../ledger/vocab", name))
		if err := os.WriteFile(filepath.Join(o.home, "datasets/all", name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, code := o.run(t, "index"); code != 0 {
		t.Fatalf("otto index: exit %d\n%s", code, out)
	}
	return o
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCommands(t *testing.T) {
	o := setup(t)
	main, pending, ok := strings.Cut(read(t, "otto/SKILL.md"), pendingMark)
	if !ok {
		t.Log("SKILL.md has no pending section")
	}
	project := read(t, "otto/references/new-project.md")

	list := append(commands(main), commands(project)...)
	if len(list) < 8 {
		t.Fatalf("found only %d commands: %q", len(list), list)
	}
	// `plan` and `plan check` need the plan that `plan new` writes.
	slices.SortStableFunc(list, func(a, b string) int {
		rank := func(s string) int {
			if strings.HasPrefix(s, "otto plan new") {
				return 0
			}
			return 1
		}
		return rank(a) - rank(b)
	})
	for _, c := range slices.Compact(list) {
		// Commands that use the network or need a source aren't run here; the
		// tests in cmd/otto do that. They must exist.
		if name := strings.Fields(c)[1]; slices.Contains([]string{"init", "add", "sync", "card", "verify"}, name) {
			if _, code := o.run(t, "help", name); code != 0 {
				t.Errorf("%s: no such command", c)
			}
			continue
		}
		want := 0
		if c == "otto plan check" {
			want = 4 // a new plan has no choices yet, and the skill names this code
		}
		out, code := o.run(t, strings.Fields(c)[1:]...)
		if code != want {
			t.Errorf("%s: exit %d, want %d\n%s", c, code, want, out)
		}
		if strings.HasPrefix(c, "otto find") && strings.Contains(out, "No cards match") {
			t.Errorf("%s: finds nothing", c)
		}
	}

	// Flags shown alone belong to find.
	for _, m := range flagRE.FindAllStringSubmatch(main+project, -1) {
		if out, code := o.run(t, append([]string{"find"}, strings.Fields(m[1])...)...); code != 0 {
			t.Errorf("otto find %s: exit %d\n%s", m[1], code, out)
		}
	}

	for _, c := range slices.Compact(commands(pending)) {
		name := strings.Fields(c)[1]
		if name == "help" {
			continue
		}
		if _, code := o.run(t, "help", name); code == 0 {
			t.Logf("%s now exists: check what the skill says about it and move it out of the pending section", c)
		}
	}
}

// What the skill quotes from the CLI's output has to be there.
func TestClaims(t *testing.T) {
	o := setup(t)
	for _, tc := range []struct{ args, want string }{
		{"find keychain --lang swift", "platform:apple/security"},
		{"find --module crypto --lang swift", "guidance: evaluator"},
		{"show platform:apple/cryptokit", "avoid_when:"},
		{"show kolonnade/poikile", "pitfalls:"},
		{"history kolonnade/poikile", "changes: "},
	} {
		if out, code := o.run(t, strings.Fields(tc.args)...); code != 0 || !strings.Contains(out, tc.want) {
			t.Errorf("otto %s: exit %d, no %q\n%s", tc.args, code, tc.want, out)
		}
	}
	o.home = t.TempDir()
	if out, code := o.run(t, "modules"); code == 0 || !strings.Contains(out, "no usable data") {
		t.Errorf("without an index: exit %d\n%s", code, out)
	}
	o.run(t, "index")
	if out, _ := o.run(t, "modules"); !strings.Contains(out, "no module catalogue") {
		t.Errorf("with an empty index:\n%s", out)
	}
}

func TestModuleList(t *testing.T) {
	var cat struct{ Modules []struct{ Module string } }
	if err := yaml.Unmarshal([]byte(read(t, "../ledger/vocab/modules.yaml")), &cat); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, m := range cat.Modules {
		want = append(want, m.Module)
	}
	for l := range strings.Lines(read(t, "otto/SKILL.md")) {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "Modules: ") {
			for _, m := range regexp.MustCompile("`([a-z-]+)`").FindAllStringSubmatch(l, -1) {
				got = append(got, m[1])
			}
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("modules in SKILL.md\ngot  %v\nwant %v", got, want)
	}
}

func TestFormat(t *testing.T) {
	text := read(t, "otto/SKILL.md")
	if n := strings.Count(text, "\n"); n > maxLines {
		t.Errorf("SKILL.md has %d lines, more than %d", n, maxLines)
	}
	parts := strings.SplitN(text, "---\n", 3)
	if len(parts) != 3 || parts[0] != "" {
		t.Fatal("SKILL.md has no frontmatter")
	}
	var meta struct{ Name, Description string }
	if err := yaml.Unmarshal([]byte(parts[1]), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Name != "otto" {
		t.Errorf("name is %q; it must match the folder", meta.Name)
	}
	if n := len(meta.Description); n == 0 || n > 1024 {
		t.Errorf("description has %d bytes; the limit is 1024", n)
	}
	for _, m := range linkRE.FindAllStringSubmatch(text, -1) {
		if _, err := os.Stat(filepath.Join("otto", m[1])); err != nil {
			t.Error(err)
		}
	}
}
