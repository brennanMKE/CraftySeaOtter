package card

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Canonical returns the card's canonical JSON, the only form that is stored and
// hashed. Two cards with the same meaning have the same canonical form:
//
//   - Keys are sorted by byte value at every level. There is no whitespace
//     between tokens and no newline at the end.
//   - Empty fields (empty strings, lists, maps and objects) are left out, and so
//     are the defaults: kind "package" and stage "established".
//   - Lists keep their order, which can carry meaning.
//   - The only number is schema, written as a plain integer.
//   - Strings are UTF-8. Only the quote, the backslash and characters below
//     U+0020 are escaped: \b \t \n \f \r where they exist, else \u00xx in
//     lowercase. HTML characters and U+2028 are not escaped.
//
// This matches RFC 8785 for every valid card. The writer is our own so that a
// change in encoding/json can't change hashes.
//
// Canonical fails only if a string is not valid UTF-8. It does not validate the
// card or enforce MaxSize.
func (c *Card) Canonical() ([]byte, error) {
	return appendJSON(nil, c.tree())
}

// Hash returns the SHA-256 of the canonical form as 64 lowercase hex digits.
func (c *Card) Hash() (string, error) {
	b, err := c.Canonical()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// tree returns the card as maps, slices, strings and integers, with empty and
// default fields left out.
func (c *Card) tree() map[string]any {
	n := *c
	if n.Kind == KindPackage {
		n.Kind = ""
	}
	if n.Stage == StageEstablished {
		n.Stage = ""
	}
	return toTree(reflect.ValueOf(n)).(map[string]any)
}

func toTree(v reflect.Value) any {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return map[string]any{}
		}
		return toTree(v.Elem())
	case reflect.Struct:
		m := map[string]any{}
		for i := range v.NumField() {
			if val := toTree(v.Field(i)); !isEmpty(val) {
				key, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
				m[key] = val
			}
		}
		return m
	case reflect.Map: // entries are kept even when their value is empty
		m := map[string]any{}
		for it := v.MapRange(); it.Next(); {
			m[it.Key().String()] = toTree(it.Value())
		}
		return m
	case reflect.Slice:
		s := make([]any, v.Len())
		for i := range s {
			s[i] = toTree(v.Index(i))
		}
		return s
	case reflect.String:
		return v.String()
	case reflect.Int:
		return v.Int()
	}
	panic("card: field type not supported: " + v.Type().String())
}

func isEmpty(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		return len(v) == 0
	case []any:
		return len(v) == 0
	case string:
		return v == ""
	case int64:
		return v == 0
	}
	return false
}

func appendJSON(b []byte, v any) ([]byte, error) {
	var err error
	switch v := v.(type) {
	case map[string]any:
		b = append(b, '{')
		for i, k := range sortedKeys(v) {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = appendString(b, k); err != nil {
				return nil, err
			}
			b = append(b, ':')
			if b, err = appendJSON(b, v[k]); err != nil {
				return nil, err
			}
		}
		return append(b, '}'), nil
	case []any:
		b = append(b, '[')
		for i, e := range v {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = appendJSON(b, e); err != nil {
				return nil, err
			}
		}
		return append(b, ']'), nil
	case string:
		return appendString(b, v)
	case int64:
		return strconv.AppendInt(b, v, 10), nil
	}
	panic(fmt.Sprintf("card: unexpected %T", v))
}

func appendString(b []byte, s string) ([]byte, error) {
	if !utf8.ValidString(s) {
		return nil, fmt.Errorf("card: string %+q is not valid UTF-8", clip(s))
	}
	b = append(b, '"')
	for i := range len(s) {
		switch ch := s[i]; {
		case ch == '"' || ch == '\\':
			b = append(b, '\\', ch)
		case ch >= 0x20:
			b = append(b, ch)
		case ch == '\b':
			b = append(b, `\b`...)
		case ch == '\t':
			b = append(b, `\t`...)
		case ch == '\n':
			b = append(b, `\n`...)
		case ch == '\f':
			b = append(b, `\f`...)
		case ch == '\r':
			b = append(b, `\r`...)
		default:
			b = fmt.Appendf(b, `\u%04x`, ch)
		}
	}
	return append(b, '"'), nil
}

func sortedKeys(m map[string]any) []string {
	return slices.Sorted(maps.Keys(m))
}

func clip(s string) string {
	if len(s) > 40 {
		return s[:40]
	}
	return s
}

// walkStrings calls f for every string value in a tree, in canonical order,
// with its field path, such as guidance.use_when[0].
func walkStrings(path string, v any, f func(path, s string)) {
	switch v := v.(type) {
	case map[string]any:
		for _, k := range sortedKeys(v) {
			p := pathKey(k)
			if path != "" {
				p = path + "." + p
			}
			walkStrings(p, v[k], f)
		}
	case []any:
		for i, e := range v {
			walkStrings(fmt.Sprintf("%s[%d]", path, i), e, f)
		}
	case string:
		f(path, v)
	}
}

// pathKey quotes a map key that could carry hostile text into a problem.
func pathKey(k string) string {
	if jsonKey.MatchString(k) && len(k) <= 64 {
		return k
	}
	return strconv.QuoteToASCII(clip(k))
}
