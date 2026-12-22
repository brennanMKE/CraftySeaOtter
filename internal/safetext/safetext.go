// Package safetext makes untrusted text safe to print. Card text reaches a
// person's terminal and an agent's context, so it may carry neither terminal
// control sequences nor anything that ends the block it is quoted in. See
// docs/registry-spec.md section 11.
package safetext

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Hidden reports characters a reader can't see or that reorder what they see:
// controls (which include ESC and the one-character CSI, U+009B), format
// characters such as bidi overrides, line and paragraph separators, other
// characters that Unicode says to show as nothing, and variation selectors other
// than the common emoji one.
func Hidden(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point) ||
		unicode.Is(unicode.Variation_Selector, r) && r != 0xFE0F
}

// Line returns s on one line, with every hidden character written as \u{hex}
// and a newline as \n. It is visible that something was there, and it does
// nothing.
func Line(s string) string {
	if !strings.ContainsFunc(s, Hidden) {
		return strings.ToValidUTF8(s, "\uFFFD")
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case Hidden(r):
			fmt.Fprintf(&b, `\u{%x}`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Block returns lines inside a Markdown fence that none of them can close. Each
// line goes through Line first.
func Block(lines []string) string {
	var body strings.Builder
	longest := 0
	for _, l := range lines {
		l = Line(l)
		run := 0
		for i := range len(l) {
			if l[i] == '`' {
				run++
				longest = max(longest, run)
			} else {
				run = 0
			}
		}
		body.WriteString(l + "\n")
	}
	fence := strings.Repeat("`", max(3, longest+1))
	return fence + "text\n" + body.String() + fence + "\n"
}

// JSON encodes v on one line. encoding/json escapes only the controls below
// U+0020; JSON also escapes the other hidden characters, so the output is safe
// on a terminal and still decodes to the same strings.
func JSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	src := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if !bytes.ContainsFunc(src, Hidden) {
		return src, nil
	}
	// Outside strings, compact JSON has no hidden characters.
	var out bytes.Buffer
	for _, r := range string(src) {
		switch {
		case !Hidden(r):
			out.WriteRune(r)
		case r > 0xFFFF:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&out, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(&out, `\u%04x`, r)
		}
	}
	return out.Bytes(), nil
}
