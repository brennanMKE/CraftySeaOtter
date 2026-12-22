package builtin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SDK is an installed Apple SDK.
type SDK struct {
	Root string // the SDK's directory
	// Developer is the platform's Developer directory. Testing frameworks ship
	// there, with Xcode, instead of in the SDK.
	Developer string
	// Symbols lists a module's public symbols with the versions the SDK
	// annotates them with. See [SymbolGraph].
	Symbols func(ctx context.Context, module string) ([]Symbol, error)
}

// SDKs maps an availability key, such as macos, to the SDK that confirms it.
type SDKs map[string]SDK

// Symbol is one public symbol of a module.
type Symbol struct {
	Path       string `json:"path"`                 // Calendar.RecurrenceRule
	Kind       string `json:"kind"`                 // struct, class, func, var and so on
	Introduced string `json:"introduced,omitempty"` // empty if the SDK doesn't say
}

// has reports whether a program built with the SDK can import module and, if
// symbol is not empty, use a type of that name from it. An Objective-C class
// matches with or without its NS prefix, which Swift drops.
func (s SDK) has(module, symbol string) (bool, error) {
	fw := filepath.Join(s.Root, "System/Library/Frameworks", module+".framework")
	// Some SDKs ship a framework that can be linked but not imported.
	if !exists(filepath.Join(fw, "Modules")) && !exists(filepath.Join(fw, "Headers")) &&
		!exists(filepath.Join(s.Root, "usr/lib/swift", module+".swiftmodule")) {
		return false, nil
	}
	if symbol == "" {
		return true, nil
	}

	name := regexp.QuoteMeta(symbol)
	re, err := regexp.Compile(`(?m)\b(struct|class|enum|protocol|actor) ` + name + `\b|^@(interface|protocol) (NS)?` + name + `\b`)
	if err != nil {
		return false, err
	}
	for _, pattern := range []string{
		filepath.Join(fw, "Modules", module+".swiftmodule", "*.swiftinterface"),
		filepath.Join(s.Root, "usr/lib/swift", module+".swiftmodule", "*.swiftinterface"),
		filepath.Join(fw, "Headers", "*.h"),
	} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			return false, err
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return false, err
			}
			if re.Match(b) {
				return true, nil
			}
		}
	}
	return false, nil
}

// hasTool reports whether the platform's testing frameworks include module.
func (s SDK) hasTool(module string) bool {
	return s.Developer != "" && exists(filepath.Join(s.Developer, "Library/Frameworks", module+".framework", "Modules"))
}

var moduleLinkRE = regexp.MustCompile(`(?m)^\s*link "([^"]+)"`)

// library looks for a C library's module map below usr/include and returns the
// library it links, if it names one.
func (s SDK) library(module string) (found bool, link string, err error) {
	var maps []string
	for _, pattern := range []string{"*.modulemap", "*/module.modulemap"} {
		files, err := filepath.Glob(filepath.Join(s.Root, "usr/include", pattern))
		if err != nil {
			return false, "", err
		}
		maps = append(maps, files...)
	}
	// A top-level module starts at the margin and its closing brace is there too.
	re, err := regexp.Compile(`(?ms)^module ` + regexp.QuoteMeta(module) + ` [^{]*\{.*?^\}`)
	if err != nil {
		return false, "", err
	}
	for _, f := range maps {
		b, err := os.ReadFile(f)
		if err != nil {
			return false, "", err
		}
		if body := re.Find(b); body != nil {
			if m := moduleLinkRE.FindSubmatch(body); m != nil {
				link = string(m[1])
			}
			return true, link, nil
		}
	}
	return false, "", nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// earliest returns the first version any of the module's top-level declarations
// is annotated with, and how many of them have a version or none. Constants and
// type aliases without a version don't count as open, because macros and string
// constants are rarely annotated.
func earliest(symbols []Symbol, kinds ...string) (first string, annotated, open int) {
	for _, y := range symbols {
		if strings.Contains(y.Path, ".") || len(kinds) > 0 && !slices.Contains(kinds, y.Kind) {
			continue
		}
		switch {
		case y.Introduced != "":
			annotated++
			if first == "" || laterVersion(first, y.Introduced) {
				first = y.Introduced
			}
		case y.Kind != "var" && y.Kind != "typealias":
			open++
		}
	}
	return first, annotated, open
}

// laterVersion reports whether a is a later version than b. Missing parts are
// zero, and a part that is not a number counts as zero.
func laterVersion(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var m, n int
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m > n
		}
	}
	return false
}

// SymbolGraph reads the symbols of an SDK's modules with the Swift toolchain,
// which understands Swift interfaces and C headers alike.
type SymbolGraph struct {
	Root   string // the SDK's directory
	Target string // such as arm64-apple-macos27.3
	Domain string // the platform's name in annotations, such as macOS
	Cache  string // directory for results; keep it outside the repo
}

// Symbols lists the public symbols of module that the platform can use.
func (g SymbolGraph) Symbols(ctx context.Context, module string) ([]Symbol, error) {
	key := sha256.New()
	// A beta can change an SDK without changing its version, but not its build.
	for _, f := range []string{"SDKSettings.json", "System/Library/CoreServices/SystemVersion.plist"} {
		b, err := os.ReadFile(filepath.Join(g.Root, f))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		key.Write(b)
	}
	file := filepath.Join(g.Cache, fmt.Sprintf("%s-%s-%s.json", module, g.Target, hex.EncodeToString(key.Sum(nil))[:16]))
	if b, err := os.ReadFile(file); err == nil {
		var symbols []Symbol
		return symbols, json.Unmarshal(b, &symbols)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	dir, err := os.MkdirTemp("", "otto-builtin-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, "xcrun", "swift-symbolgraph-extract", "-module-name", module, "-sdk", g.Root,
		"-target", g.Target, "-output-dir", dir, "-minimum-access-level", "public", "-skip-synthesized-members")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("reading the symbols of %s for %s: %w: %.200s", module, g.Target, err, stderr.String())
	}
	b, err := os.ReadFile(filepath.Join(dir, module+".symbols.json"))
	if err != nil {
		return nil, err
	}
	symbols, err := parseSymbolGraph(b, g.Domain)
	if err != nil {
		return nil, err
	}
	if b, err = json.Marshal(symbols); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(g.Cache, 0o755); err != nil {
		return nil, err
	}
	return symbols, os.WriteFile(file, b, 0o644)
}

func parseSymbolGraph(data []byte, domain string) ([]Symbol, error) {
	var graph struct {
		Symbols []struct {
			Kind struct {
				Identifier string `json:"identifier"`
			} `json:"kind"`
			PathComponents []string `json:"pathComponents"`
			Availability   []struct {
				Domain      string `json:"domain"`
				Unavailable bool   `json:"isUnconditionallyUnavailable"`
				Introduced  *struct {
					Major int `json:"major"`
					Minor int `json:"minor"`
				} `json:"introduced"`
			} `json:"availability"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(data, &graph); err != nil {
		return nil, err
	}
	symbols := []Symbol{}
next:
	for _, y := range graph.Symbols {
		out := Symbol{Path: strings.Join(y.PathComponents, "."), Kind: strings.TrimPrefix(y.Kind.Identifier, "swift.")}
		for _, a := range y.Availability {
			if a.Domain != domain && a.Domain != "" {
				continue
			}
			if a.Unavailable {
				continue next
			}
			if a.Domain == domain && a.Introduced != nil {
				out.Introduced = fmt.Sprintf("%d.%d", a.Introduced.Major, a.Introduced.Minor)
			}
		}
		symbols = append(symbols, out)
	}
	return symbols, nil
}
