package builtin

import (
	"bufio"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/doc"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

var (
	goAPIFile = regexp.MustCompile(`^go1(?:\.([0-9]+))?\.txt$`)
	// pkg log/syslog (linux-amd64), const LOG_ALERT = 1
	goAPILine = regexp.MustCompile(`^pkg ([a-z0-9/]+)(?: \(([a-z0-9]+)-[a-z0-9]+(-cgo)?\))?, `)
	// The doc comment convention, plus the version where the comment gives it.
	goDeprecated  = regexp.MustCompile(`(?m)^Deprecated: (?:(?:As of|Since) Go (1\.[0-9]+))?`)
	goDocLink     = regexp.MustCompile(`\[([^\[\]]+)\]`)
	goosPlatforms = map[string]string{"darwin": "macos", "linux": "linux", "windows": "windows"}
)

type goPackage struct {
	minor     int             // introduced in Go 1.minor
	everyOS   bool            // some of its API is the same everywhere
	platforms map[string]bool // where the rest of its API is, from builds without cgo
}

// GoCards builds a card for every public standard-library package in the
// toolchain at goroot. The Go version that added a package comes from
// api/go1*.txt; its summary and deprecation come from its own doc comment.
// Packages missing from the API files have no known version and get no card.
func GoCards(goroot string, seed *Seed) ([]*card.Card, []Issue, error) {
	if seed.Lang != "go" {
		return nil, nil, errors.New("builtin: the seed list is not for go")
	}
	pkgs, err := readGoAPI(filepath.Join(goroot, "api"))
	if err != nil {
		return nil, nil, err
	}
	src := filepath.Join(goroot, "src")
	inSource, err := goSourcePackages(src)
	if err != nil {
		return nil, nil, err
	}

	var cards []*card.Card
	var issues []Issue
	for _, p := range inSource {
		if pkgs[p] == nil {
			issues = append(issues, Issue{Unindexed, goID(p), "is in the toolchain's source but not in its API files"})
		}
	}
	entries := map[string]Entry{}
	for _, e := range seed.Entries() {
		entries[e.Name] = e
		if pkgs[e.Name] == nil {
			issues = append(issues, Issue{Refused, goID(e.Name), "is not in the toolchain's API files"})
		}
	}
	for _, p := range slices.Sorted(maps.Keys(pkgs)) {
		if !slices.Contains(inSource, p) {
			issues = append(issues, Issue{Mismatch, goID(p), "is in the API files but not in the toolchain's source; no card"})
			continue
		}
		e, seeded := entries[p]
		if !seeded {
			issues = append(issues, Issue{Unseeded, goID(p), "has no keywords in the seed list"})
		}
		text, err := goDoc(src, p)
		if err != nil {
			return nil, nil, err
		}
		sum, err := summary(e, goDocLink.ReplaceAllString(new(doc.Package).Synopsis(text), "$1"))
		if err != nil {
			issues = append(issues, Issue{Refused, goID(p), err.Error()})
			continue
		}
		a := card.Availability{Introduced: "1." + strconv.Itoa(pkgs[p].minor)}
		status := card.StatusActive
		if m := goDeprecated.FindStringSubmatch(text); m != nil {
			status, a.Deprecated = card.StatusDeprecated, m[1]
		}
		cards = append(cards, &card.Card{
			Schema:       card.SchemaVersion,
			Kind:         card.KindStdlib,
			PackageID:    goID(p),
			Name:         p,
			Summary:      sum,
			DocsURL:      "https://pkg.go.dev/" + p,
			Tags:         &card.Tags{Lang: []string{"go"}, Platform: pkgs[p].platformTags()},
			Keywords:     e.Keywords,
			Use:          []card.Use{{Lang: "go", Import: "import " + strconv.Quote(p)}},
			Availability: map[string]card.Availability{"go": a},
			SourceIndex:  &card.SourceIndex{Name: "go-api"},
			Guidance:     e.Guidance.card(),
			Status:       status,
		})
	}
	sortIssues(issues)
	return cards, issues, nil
}

func goID(p string) string { return "stdlib:go/" + p }

// platformTags returns nil when the platforms are unknown: the API files cover no
// Windows build with cgo, so a package seen only with cgo proves nothing.
func (p *goPackage) platformTags() []string {
	var tags []string
	for _, t := range slices.Sorted(maps.Values(goosPlatforms)) {
		if p.everyOS || p.platforms[t] {
			tags = append(tags, t)
		}
	}
	return tags
}

// readGoAPI returns the public packages named in the released API files. The
// files in api/next describe unreleased versions and are left alone.
func readGoAPI(dir string) (map[string]*goPackage, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	pkgs := map[string]*goPackage{}
	for _, f := range files {
		m := goAPIFile.FindStringSubmatch(f.Name())
		if m == nil {
			continue
		}
		minor := 0
		if m[1] != "" {
			if minor, err = strconv.Atoi(m[1]); err != nil {
				return nil, err
			}
		}
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			m := goAPILine.FindStringSubmatch(sc.Text())
			if m == nil || !publicGoPath(m[1]) {
				continue
			}
			p := pkgs[m[1]]
			if p == nil {
				p = &goPackage{minor: minor, platforms: map[string]bool{}}
				pkgs[m[1]] = p
			}
			p.minor = min(p.minor, minor)
			if m[2] == "" {
				p.everyOS = true
			} else if m[3] == "" {
				p.platforms[goosPlatforms[m[2]]] = true
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("builtin: no Go API files in %s", dir)
	}
	return pkgs, nil
}

func publicGoPath(p string) bool {
	for s := range strings.SplitSeq(p, "/") {
		if s == "internal" || s == "vendor" || s == "testdata" || s == "cmd" {
			return false
		}
	}
	return true
}

// goSourcePackages lists the public library packages below src.
func goSourcePackages(src string) ([]string, error) {
	var pkgs []string
	err := filepath.WalkDir(src, func(dir string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || dir == src {
			return err
		}
		rel, err := filepath.Rel(src, dir)
		if err != nil {
			return err
		}
		p := filepath.ToSlash(rel)
		if base := path.Base(p); !publicGoPath(p) || strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".") {
			return filepath.SkipDir
		}
		files, err := goFiles(dir)
		if err != nil {
			return err
		}
		if len(files) > 0 {
			pkgs = append(pkgs, p)
		}
		return nil
	})
	slices.Sort(pkgs)
	return pkgs, err
}

// goFiles returns the names of the Go files that make up the package in dir on
// linux/amd64, so the result doesn't depend on the machine. If build tags leave
// none, it returns every file of the library package there.
func goFiles(dir string) ([]string, error) {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled, ctx.BuildTags = "linux", "amd64", true, nil
	all, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	var matched, library []string
	for _, f := range all {
		name := filepath.Base(f)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.PackageClauseOnly)
		if err != nil {
			return nil, err
		}
		if parsed.Name.Name == "main" {
			continue
		}
		library = append(library, f)
		if ok, err := ctx.MatchFile(dir, name); err != nil {
			return nil, err
		} else if ok {
			matched = append(matched, f)
		}
	}
	if len(matched) > 0 {
		return matched, nil
	}
	return library, nil
}

// goDoc returns the package's doc comment.
func goDoc(src, p string) (string, error) {
	files, err := goFiles(filepath.Join(src, filepath.FromSlash(p)))
	if err != nil {
		return "", err
	}
	var docs []string
	for _, f := range files { // sorted by name, like go doc
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			return "", err
		}
		if t := docText(parsed); t != "" {
			docs = append(docs, t)
		}
	}
	return strings.Join(docs, "\n"), nil
}

func docText(f *ast.File) string {
	if f.Doc == nil {
		return ""
	}
	return f.Doc.Text()
}
