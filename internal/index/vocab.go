package index

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/brennanMKE/CraftySeaOtter/internal/home"
	"github.com/brennanMKE/CraftySeaOtter/internal/vocab"
)

// The entries of the vocabulary files; see package vocab.
type (
	Keyword         = vocab.Keyword
	Module          = vocab.Module
	Blueprint       = vocab.Blueprint
	BlueprintModule = vocab.BlueprintModule
)

// Stages lists the build stages in order.
var Stages = vocab.Stages

// ValidName reports whether s has the form of a keyword, module or blueprint name.
func ValidName(s string) bool { return vocab.ValidName(s) }

// NormalizeName puts a name as people type it into the vocabulary's form.
func NormalizeName(s string) string { return vocab.NormalizeName(s) }

type vocabulary struct {
	keywords   []Keyword
	modules    []Module
	blueprints []Blueprint

	// source holds the source of each keyword and synonym.
	source map[string]string
	// defined holds each keyword as its dataset wrote it, to compare others with.
	defined map[string]Keyword
	// public says for each kind of file whether a public one was "read" or, if none
	// was, "refused".
	public map[string]string
}

// claim records who defined a keyword or synonym. It returns false if another source has it.
func (v *vocabulary) claim(name, source string) bool {
	if v.source == nil {
		v.source = map[string]string{}
	}
	if have, ok := v.source[name]; ok {
		return have == source
	}
	v.source[name] = source
	return true
}

// add merges one dataset's vocabulary files. The first dataset to define a name
// wins; a different definition in a later one is reported. Public datasets must come
// first: a company's source may add names, but not change what a public one means.
// That includes the public synonyms.
//
// A file that can't be read is refused, and the others still count.
func (v *vocabulary) add(dir, dataset, source string, warn func(string, ...any), refuse func(file, reason string)) {
	if v.defined == nil {
		v.defined, v.public = map[string]Keyword{}, map[string]string{}
	}
	conflict := func(what, name string) { warn("dataset %s defines %s %s differently; ignored", dataset, what, name) }

	for _, k := range readVocabulary(v, dir, "keywords", dataset, source, vocab.Keywords, warn, refuse) {
		if o, ok := v.defined[k.Keyword]; ok {
			if !reflect.DeepEqual(o, k) {
				conflict("keyword", k.Keyword)
			}
			continue
		}
		if !v.claim(k.Keyword, source) {
			conflict("keyword", k.Keyword) // it is another source's synonym
			continue
		}
		v.defined[k.Keyword] = k
		k.Synonyms = slices.DeleteFunc(slices.Clone(k.Synonyms), func(s string) bool {
			if v.claim(s, source) {
				return false
			}
			if ValidName(s) {
				conflict("synonym", s)
			}
			return true
		})
		v.keywords = append(v.keywords, k)
	}
	for _, m := range readVocabulary(v, dir, "modules", dataset, source, vocab.Modules, warn, refuse) {
		if i := slices.IndexFunc(v.modules, func(o Module) bool { return o.Module == m.Module }); i < 0 {
			v.modules = append(v.modules, m)
		} else if !reflect.DeepEqual(v.modules[i], m) {
			conflict("module", m.Module)
		}
	}
	for _, b := range readVocabulary(v, dir, "blueprints", dataset, source, vocab.Blueprints, warn, refuse) {
		if i := slices.IndexFunc(v.blueprints, func(o Blueprint) bool { return o.ID == b.ID }); i < 0 {
			v.blueprints = append(v.blueprints, b)
		} else if !reflect.DeepEqual(v.blueprints[i], b) {
			conflict("blueprint", b.ID)
		}
	}
}

// readVocabulary reads one file, <kind>.yaml. A dataset doesn't have to have one.
func readVocabulary[T any](v *vocabulary, dir, kind, dataset, source string, parse func([]byte) ([]T, []int, error), warn func(string, ...any), refuse func(file, reason string)) []T {
	name := kind + ".yaml"
	data, err := readLimited(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var list []T
	var invalid []int
	if err != nil {
		err = errors.New("it can't be read")
	} else {
		list, invalid, err = parse(data)
	}
	public := source == home.PublicSource
	if err != nil {
		refuse(name, fmt.Sprintf("%v; its %s are left out, so filters and lists may miss some", err, kind))
		if public && v.public[kind] == "" {
			v.public[kind] = "refused"
		}
		return nil
	}
	if public {
		v.public[kind] = "read"
	} else if v.public[kind] == "refused" {
		warn("the %s of dataset %s were ignored: the public ones, which they may not redefine, can't be read", kind, dataset)
		return nil
	}
	for range invalid {
		warn("dataset %s has an invalid entry in %s; ignored", dataset, name)
	}
	return list
}

// readLimited reads a file, but no more than is needed to see that it is too large.
func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, vocab.MaxFile+1))
}

// ancestors returns a keyword and its parents, nearest first.
func (v *vocabulary) ancestors(keyword string) []string {
	out := []string{keyword}
	for {
		i := slices.IndexFunc(v.keywords, func(k Keyword) bool { return k.Keyword == out[len(out)-1] })
		if i < 0 || v.keywords[i].Parent == "" || slices.Contains(out, v.keywords[i].Parent) {
			return out
		}
		out = append(out, v.keywords[i].Parent)
	}
}
