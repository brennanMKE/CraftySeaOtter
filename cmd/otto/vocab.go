package main

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/internal/index"
	"github.com/brennanMKE/CraftySeaOtter/internal/safetext"
)

const indexHelp = `Reads cards/ and datasets/ in the home directory, checks every card against its
hash, and replaces index.sqlite. A card that fails is left out and listed, and
the exit code is 4. So is a card that its source may not supply: the source public
supplies ids without a company's prefix, and any other source only ids with its
own. A dataset whose manifest isn't signed by a key trusted for its source is left
out whole. A vocabulary file that can't be read is left out too, with exit code 4,
and filters may then not know every keyword or module. Lookups keep working from the old index meanwhile.
`

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// optionalArg parses a command that takes at most one argument.
func (a *app) optionalArg(command, arg string, args []string) (string, error) {
	words, err := a.parse(a.flags(), args)
	if err != nil {
		return "", err
	}
	if len(words) > 1 || arg == "" && len(words) > 0 {
		return "", usageError("usage: %s", strings.TrimSpace(a.name+" "+command+" "+arg))
	}
	if len(words) == 0 {
		return "", nil
	}
	return index.NormalizeName(words[0]), nil
}

func printList[T any](a *app, list []T) error {
	for _, v := range list {
		if err := a.printJSON(v); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) keywords(args []string) error {
	prefix, err := a.optionalArg("keywords", "[<prefix>]", args)
	if err != nil {
		return err
	}
	db, err := a.openIndex()
	if err != nil {
		return err
	}
	defer db.Close()
	list, err := db.Keywords(prefix)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		if all, err := db.Keywords(""); err != nil {
			return err
		} else if len(all) == 0 {
			return a.noVocabulary("keyword vocabulary")
		}
		_, similar, _, err := db.ResolveKeyword(prefix)
		if err != nil {
			return err
		}
		a.note("no keyword starts with %q", prefix)
		if len(similar) > 0 {
			a.note("close matches: %s", strings.Join(similar, ", "))
		}
		return nil
	}
	if a.json {
		return printList(a, list)
	}
	var f fields
	for _, k := range list {
		name := k.Keyword
		if k.Parent != "" {
			name += " (under " + k.Parent + ")"
		}
		f = append(f, name+": "+k.Meaning)
		if len(k.Synonyms) > 0 {
			f = append(f, "  also: "+strings.Join(k.Synonyms, ", "))
		}
	}
	a.block(f)
	return nil
}

// moduleBuiltin is a built-in that covers a module, and whether its card is here.
type moduleBuiltin struct {
	PackageID string `json:"package_id"`
	HasCard   bool   `json:"has_card"`
}

func (a *app) modules(args []string) error {
	name, err := a.optionalArg("modules", "[<name>]", args)
	if err != nil {
		return err
	}
	db, err := a.openIndex()
	if err != nil {
		return err
	}
	defer db.Close()
	list, err := db.Modules()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return a.noVocabulary("module catalogue")
	}
	if name != "" {
		if name, err = a.resolveModule(db, name); err != nil {
			return err
		}
		i := slices.IndexFunc(list, func(m index.Module) bool { return m.Module == name })
		return a.printModule(db, list[i])
	}
	if a.json {
		type short struct {
			Module string `json:"module"`
			Job    string `json:"job"`
		}
		for _, m := range list {
			if err := a.printJSON(short{m.Module, m.Job}); err != nil {
				return err
			}
		}
		return nil
	}
	var f fields
	for _, m := range list {
		f.add(m.Module, m.Job)
	}
	a.block(f)
	a.printf("Run `%s modules <name>` for a module's interface, keywords and built-ins.\n", a.name)
	return nil
}

func (a *app) printModule(db *index.DB, m index.Module) error {
	var ids []string
	for _, k := range sortedKeys(m.Builtins) {
		ids = append(ids, m.Builtins[k]...)
	}
	has, err := db.Has(ids)
	if err != nil {
		return err
	}
	if a.json {
		builtins := map[string][]moduleBuiltin{}
		for k, list := range m.Builtins {
			builtins[k] = []moduleBuiltin{}
			for _, id := range list {
				builtins[k] = append(builtins[k], moduleBuiltin{id, has[id]})
			}
		}
		return a.printJSON(struct {
			index.Module
			Builtins map[string][]moduleBuiltin `json:"builtins"`
		}{m, builtins})
	}
	a.printf("%s\n", a.style(styleBold, m.Module))
	var f fields
	f.add("job", m.Job)
	f.items("not_responsible_for", m.NotResponsibleFor)
	f.items("interface", m.Interface)
	f.list("keywords", m.Keywords)
	missing := false
	for _, k := range sortedKeys(m.Builtins) {
		var marked []string
		for _, id := range m.Builtins[k] {
			if !has[id] {
				id, missing = id+" (no card)", true
			}
			marked = append(marked, id)
		}
		f.items("built in, "+k, marked)
	}
	a.block(f)
	if missing {
		a.printf("\"no card\" means that this index can't show it; the built-in may still exist.\n")
	}
	return nil
}

// noVocabulary is the error for data that came without its vocabulary.
func (a *app) noVocabulary(what string) error {
	return &cliError{exit: exitFailure, code: "no_vocabulary", message: sprintf("the index has no %s; `%s datasets` lists the data it was built from", what, a.name)}
}

func (a *app) blueprints(args []string) error {
	id, err := a.optionalArg("blueprints", "[<id>]", args)
	if err != nil {
		return err
	}
	db, err := a.openIndex()
	if err != nil {
		return err
	}
	defer db.Close()
	if id != "" {
		b, err := findBlueprint(db, id)
		if err != nil {
			return err
		}
		if a.json {
			return a.printJSON(b)
		}
		a.printBlueprint(*b)
		return nil
	}
	list, err := db.Blueprints()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return a.noVocabulary("blueprints")
	}
	if a.json {
		return printList(a, list)
	}
	for i, b := range list {
		if i > 0 {
			a.printf("\n")
		}
		a.printf("%s\n", a.style(styleBold, b.ID))
		var f fields
		f.add("title", b.Title)
		f.items("use_when", b.UseWhen)
		f.items("avoid_when", b.AvoidWhen)
		a.block(f)
	}
	return nil
}

func findBlueprint(db *index.DB, id string) (*index.Blueprint, error) {
	list, err := db.Blueprints()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, b := range list {
		if b.ID == id {
			return &b, nil
		}
		ids = append(ids, b.ID)
	}
	similar := index.Closest(id, ids)
	if len(similar) == 0 {
		similar = ids
	}
	return nil, notFound(similar, "there is no blueprint %q", id)
}

func (a *app) printBlueprint(b index.Blueprint) {
	a.printf("%s\n", a.style(styleBold, b.ID))
	var f fields
	f.add("title", b.Title)
	f.items("use_when", b.UseWhen)
	f.items("avoid_when", b.AvoidWhen)
	a.block(f)
	for _, stage := range index.Stages {
		first := true
		for _, m := range b.Modules {
			if m.Stage != stage {
				continue
			}
			if first {
				a.heading(stage)
				first = false
			}
			line := m.Module // names are checked when the index is built
			if m.Optional {
				line += " (optional)"
			}
			if len(m.DependsOn) > 0 {
				line += ", after " + strings.Join(m.DependsOn, ", ")
			}
			a.printf("- %s\n", line)
		}
	}
}

func (a *app) index(args []string) error {
	if _, err := a.optionalArg("index", "", args); err != nil {
		return err
	}
	dir, err := a.homeDir()
	if err != nil {
		return err
	}
	ctx, stop := netContext()
	defer stop()
	unlock, err := a.lock(ctx, dir)
	if err != nil {
		return err
	}
	defer unlock()
	_, cfg, err := a.config()
	if err != nil {
		return err
	}
	for _, w := range cfg.Warnings {
		a.note("%s", w)
	}
	report, err := index.Build(ctx, dir, index.Options{Sources: cfg.InstalledSource})
	if err != nil {
		return err
	}
	if a.json {
		if err := a.printJSON(report); err != nil {
			return err
		}
	} else {
		a.printReport(report)
	}
	if len(report.Refused) > 0 {
		return exitError(exitProblems)
	}
	return nil
}

func (a *app) printReport(report *index.Report) {
	{
		a.printf("Indexed %d %s from %d %s: %d keywords, %d modules, %d blueprints.\n",
			report.Cards, plural(report.Cards, "card", "cards"), report.Datasets, plural(report.Datasets, "dataset", "datasets"),
			report.Keywords, report.Modules, report.Blueprints)
		for _, w := range report.Warnings {
			a.printf("%s: %s\n", a.style(styleYellow, "Warning"), safetext.Line(w))
		}
		for _, r := range report.Refused {
			where := strings.TrimSpace(r.PackageID + " in " + r.Dataset)
			switch {
			case r.Line > 0:
				where += sprintf(" line %d", r.Line)
			case r.File != "":
				where = r.File + " in " + r.Dataset
			case r.PackageID == "":
				where = "dataset " + r.Dataset
			}
			a.printf("%s: %s: %s\n", a.style(styleRed, "Refused"), safetext.Line(where), safetext.Line(r.Reason))
		}
		for _, id := range report.LocalReplaced {
			a.printf("Local card replaced by a dataset's: %s\n", id)
		}
	}
}

// version is set by the release build: -ldflags "-X main.version=v0.1.0".
var version = ""

func (a *app) version(args []string) error {
	if _, err := a.optionalArg("version", "", args); err != nil {
		return err
	}
	v, commit := version, ""
	if info, ok := debug.ReadBuildInfo(); ok {
		if v == "" {
			v = info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				commit = s.Value
			}
		}
	}
	if v == "" || v == "(devel)" {
		v = "dev"
	}
	if a.json {
		return a.printJSON(map[string]string{"name": a.name, "version": v, "commit": commit, "go": runtime.Version()})
	}
	a.printf("%s %s\n", a.name, v)
	return nil
}
