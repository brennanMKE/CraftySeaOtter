package card

import (
	"errors"
	"regexp"
	"strings"
)

// ID is a parsed package id. There are four forms, all lowercase:
//
//	<owner>/<name>             a public package, named after its GitHub repo
//	<company>:<host>/<path>    a company's private package
//	platform:<vendor>/<name>   an operating-system framework or library
//	stdlib:<lang>/<path>       a standard-library package
//
// The words platform and stdlib are reserved, so no company can use them, and a
// GitHub owner can't contain a colon. The forms therefore never collide.
type ID struct {
	Kind    Kind
	Company string // set only for a company's private package
	Path    string // the id without its prefix; at least two segments, safe as a relative file path
}

const maxID = 255

var (
	ownerRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	hostRE  = regexp.MustCompile(`^[a-z0-9]+(-+[a-z0-9]+)*(\.[a-z0-9]+(-+[a-z0-9]+)*)*$`)
	segRE   = regexp.MustCompile(`^[a-z0-9._-]+$`)
	// Library and language names can hold a plus sign: libstdc++, c++.
	builtInSegRE = regexp.MustCompile(`^[a-z0-9._+-]+$`)
)

// ParseID parses a package id and checks its grammar.
func ParseID(s string) (ID, error) {
	if len(s) > maxID {
		return ID{}, errors.New("id is longer than 255 bytes")
	}
	prefix, path, hasPrefix := strings.Cut(s, ":")
	if !hasPrefix {
		prefix, path = "", s
	}
	segs := strings.Split(path, "/")
	id := ID{Kind: KindPackage, Path: path}
	seg := segRE
	switch {
	case !hasPrefix:
		if len(segs) != 2 || !ownerRE.MatchString(segs[0]) || len(segs[0]) > 39 || len(segs[1]) > 100 {
			return ID{}, errors.New("package id must be <owner>/<name> in lowercase")
		}
	case prefix == string(KindPlatform):
		id.Kind, seg = KindPlatform, builtInSegRE
		if len(segs) != 2 {
			return ID{}, errors.New("platform id must be platform:<vendor>/<name>")
		}
	case prefix == string(KindStdlib):
		id.Kind, seg = KindStdlib, builtInSegRE
		if len(segs) < 2 {
			return ID{}, errors.New("stdlib id must be stdlib:<lang>/<path>")
		}
	default:
		id.Company = prefix
		if !ownerRE.MatchString(prefix) || len(segs) < 2 || !hostRE.MatchString(segs[0]) {
			return ID{}, errors.New("private package id must be <company>:<host>/<path> in lowercase")
		}
	}
	for _, s := range segs {
		if !seg.MatchString(s) || s == "." || s == ".." {
			return ID{}, errors.New("id has an empty or invalid path segment")
		}
	}
	return id, nil
}
