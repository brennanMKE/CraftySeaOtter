package builtin

import (
	"os"
	"path/filepath"
	"regexp"
)

// SDK is the root directory of an installed Apple SDK.
type SDK string

// SDKs maps an availability key, such as macos, to the SDK that confirms it.
type SDKs map[string]SDK

// has reports whether a program built with the SDK can import module and, if
// symbol is not empty, use a type of that name from it. An Objective-C class
// matches with or without its NS prefix, which Swift drops.
func (s SDK) has(module, symbol string) (bool, error) {
	fw := filepath.Join(string(s), "System/Library/Frameworks", module+".framework")
	// Some SDKs ship a framework that can be linked but not imported.
	importable := []string{
		filepath.Join(fw, "Modules"),
		filepath.Join(fw, "Headers"),
		filepath.Join(string(s), "usr/lib/swift", module+".swiftmodule"),
	}
	found := false
	for _, p := range importable {
		if _, err := os.Stat(p); err == nil {
			found = true
		}
	}
	if !found || symbol == "" {
		return found, nil
	}

	name := regexp.QuoteMeta(symbol)
	re, err := regexp.Compile(`(?m)\b(struct|class|enum|protocol|actor) ` + name + `\b|^@(interface|protocol) (NS)?` + name + `\b`)
	if err != nil {
		return false, err
	}
	for _, pattern := range []string{
		filepath.Join(fw, "Modules", module+".swiftmodule", "*.swiftinterface"),
		filepath.Join(string(s), "usr/lib/swift", module+".swiftmodule", "*.swiftinterface"),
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
