package ingest

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// This file reads the small part of YAML that .otto/guidance.yaml needs, so that
// the module needs no YAML library: mappings, lists of strings, plain and quoted
// one-line strings, block strings (| and >), one-line [a, b] lists and comments.
// Every scalar is a string. Anything else is an error that names the line, never
// a guess: anchors, tags, {flow maps}, strings that go on over several lines, and
// a plain "key: value" inside a list.

type yamlParser struct {
	lines []string
	n     int // index of the current line
}

var yamlKeyRE = regexp.MustCompile(`^([a-z][a-z0-9_]*):(?:\s+(.*))?$`)

// parseYAML returns a map whose values are string, []any of strings, or maps.
func parseYAML(data []byte) (map[string]any, error) {
	if len(data) > maxFile {
		return nil, fmt.Errorf("yaml: larger than %d bytes", maxFile)
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("yaml: not valid UTF-8")
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	p := &yamlParser{lines: strings.Split(text, "\n")}
	p.skip()
	if p.n < len(p.lines) && strings.TrimRight(p.lines[p.n], " ") == "---" {
		p.n++
	}
	m, err := p.mapping(0, 0)
	if err != nil {
		return nil, err
	}
	if p.skip(); p.n < len(p.lines) {
		return nil, p.errorf("unexpected indentation or content")
	}
	return m, nil
}

func (p *yamlParser) errorf(format string, args ...any) error {
	return fmt.Errorf("yaml: line %d: %s", p.n+1, fmt.Sprintf(format, args...))
}

// skip moves past blank lines and comments.
func (p *yamlParser) skip() {
	for p.n < len(p.lines) {
		if s := strings.TrimSpace(p.lines[p.n]); s != "" && s[0] != '#' {
			return
		}
		p.n++
	}
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

// next skips to the next line with content and returns its indentation, or -1.
func (p *yamlParser) next() int {
	if p.skip(); p.n == len(p.lines) {
		return -1
	}
	return indentOf(p.lines[p.n])
}

func (p *yamlParser) mapping(indent, depth int) (map[string]any, error) {
	if depth > 4 {
		return nil, p.errorf("nested too deeply")
	}
	m := map[string]any{}
	for p.next() == indent {
		km := yamlKeyRE.FindStringSubmatch(p.lines[p.n][indent:])
		if km == nil {
			return nil, p.errorf("expected \"key: value\"")
		}
		key, rest := km[1], stripComment(km[2])
		if _, ok := m[key]; ok {
			return nil, p.errorf("key %s is repeated", key)
		}
		if rest != "" {
			v, err := p.value(rest, indent, true)
			if err != nil {
				return nil, err
			}
			m[key] = v
			continue
		}
		p.n++
		in := p.next()
		switch {
		case in >= indent && strings.HasPrefix(p.lines[p.n][in:]+" ", "- "):
			l, err := p.list(in)
			if err != nil {
				return nil, err
			}
			m[key] = l
		case in > indent:
			sub, err := p.mapping(in, depth+1)
			if err != nil {
				return nil, err
			}
			m[key] = sub
		default:
			// An empty value means the same as an absent key.
		}
	}
	return m, nil
}

func (p *yamlParser) list(indent int) ([]any, error) {
	l := []any{}
	for p.next() == indent {
		item, ok := strings.CutPrefix(p.lines[p.n][indent:], "- ")
		if !ok {
			break // the parent's next key, at the same indentation as its list
		}
		item = stripComment(strings.TrimSpace(item))
		if item == "" {
			return nil, p.errorf("empty list item")
		}
		v, err := p.value(item, indent, false)
		if err != nil {
			return nil, err
		}
		l = append(l, v)
	}
	return l, nil
}

// stripComment drops a comment from a value that doesn't start with a quote.
func stripComment(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "#") {
		return ""
	}
	if s != "" && s[0] != '"' && s[0] != '\'' && s[0] != '[' {
		if i := strings.Index(s, " #"); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	return s
}

// value reads a value that starts on the current line and moves past it.
func (p *yamlParser) value(s string, indent int, flow bool) (any, error) {
	if s[0] == '|' || s[0] == '>' {
		return p.block(s, indent)
	}
	var v any
	if s[0] == '[' && flow {
		l, rest, err := p.flowList(s[1:])
		if err != nil {
			return nil, err
		}
		if stripComment(rest) != "" {
			return nil, p.errorf("unexpected text after the list")
		}
		v = l
	} else {
		str, rest, err := p.scalar(s, false)
		if err != nil {
			return nil, err
		}
		if stripComment(rest) != "" {
			return nil, p.errorf("unexpected text after the string")
		}
		v = str
	}
	p.n++
	if in := p.next(); in > indent {
		return nil, p.errorf("a string over several lines needs a block: | or >")
	}
	return v, nil
}

func (p *yamlParser) flowList(s string) ([]any, string, error) {
	l := []any{}
	for {
		s = strings.TrimSpace(s)
		if rest, ok := strings.CutPrefix(s, "]"); ok {
			return l, rest, nil
		}
		if s == "" {
			return nil, "", p.errorf("the list must end on the same line")
		}
		str, rest, err := p.scalar(s, true)
		if err != nil {
			return nil, "", err
		}
		l = append(l, str)
		s = strings.TrimSpace(rest)
		if rest, ok := strings.CutPrefix(s, ","); ok {
			s = rest
		} else if !strings.HasPrefix(s, "]") {
			return nil, "", p.errorf("expected , or ]")
		}
	}
}

// scalar reads one string and returns what follows it.
func (p *yamlParser) scalar(s string, inList bool) (string, string, error) {
	switch s[0] {
	case '"':
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
			} else if s[i] == '"' {
				var v string
				// JSON's escapes are the ones of YAML that are worth having.
				if err := json.Unmarshal([]byte(s[:i+1]), &v); err != nil {
					return "", "", p.errorf("invalid escape in a string")
				}
				return v, s[i+1:], nil
			}
		}
		return "", "", p.errorf("the string must end on the same line")
	case '\'':
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] != '\'' {
				b.WriteByte(s[i])
			} else if i+1 < len(s) && s[i+1] == '\'' {
				b.WriteByte('\'')
				i++
			} else {
				return b.String(), s[i+1:], nil
			}
		}
		return "", "", p.errorf("the string must end on the same line")
	}
	rest := ""
	if inList {
		if i := strings.IndexAny(s, ",]"); i >= 0 {
			s, rest = s[:i], s[i:]
		}
		s = strings.TrimSpace(s)
	}
	if s == "" || strings.ContainsRune("&*!|>%@`{}[],?#\"'", rune(s[0])) || strings.HasPrefix(s, "- ") || s == "-" {
		return "", "", p.errorf("put this string in quotes")
	}
	if strings.Contains(s, ": ") || strings.HasSuffix(s, ":") {
		return "", "", p.errorf("a string with a colon and a space needs quotes")
	}
	if s == "~" || s == "null" {
		return "", "", p.errorf("null is not allowed; leave the key out")
	}
	return s, rest, nil
}

// block reads a literal (|) or folded (>) string.
func (p *yamlParser) block(head string, indent int) (string, error) {
	style, chomp := head[0], head[1:]
	if chomp != "" && chomp != "-" {
		return "", p.errorf("only |, |-, > and >- blocks are supported")
	}
	p.n++
	var lines []string
	in := -1
	for ; p.n < len(p.lines); p.n++ {
		line := p.lines[p.n]
		if strings.TrimSpace(line) == "" {
			lines = append(lines, "")
			continue
		}
		cur := indentOf(line)
		if in < 0 {
			if cur <= indent {
				break
			}
			in = cur
		}
		if cur < in {
			if cur > indent {
				return "", p.errorf("a line of the block is indented too little")
			}
			break
		}
		if style == '>' && cur > in {
			return "", p.errorf("lines of a > block must have the same indentation")
		}
		lines = append(lines, line[in:])
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "", p.errorf("empty block")
	}
	text := strings.Join(lines, "\n")
	if style == '>' {
		var b strings.Builder
		breaks := 0
		for i, l := range lines {
			if l == "" {
				breaks++
				continue
			}
			if breaks > 0 {
				b.WriteString(strings.Repeat("\n", breaks))
			} else if i > 0 {
				b.WriteByte(' ')
			}
			breaks = 0
			b.WriteString(l)
		}
		text = b.String()
	}
	if chomp == "" {
		text += "\n"
	}
	return text, nil
}
