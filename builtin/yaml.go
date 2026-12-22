package builtin

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// parseYAML reads the small part of YAML that seed lists use, so the module
// needs no dependency: block maps and lists indented with spaces, flow lists of
// plain words, plain and double-quoted scalars on one line, and comments. Every
// scalar is a string. Anything else is an error, never a guess.
func parseYAML(data []byte) (any, error) {
	var p yamlParser
	for i, raw := range strings.Split(string(data), "\n") {
		s := strings.TrimRight(stripComment(raw), " \r")
		text := strings.TrimLeft(s, " ")
		if text == "" {
			continue
		}
		if strings.Contains(s, "\t") {
			return nil, fmt.Errorf("line %d: tabs are not allowed", i+1)
		}
		p.lines = append(p.lines, yamlLine{i + 1, len(s) - len(text), text})
	}
	if len(p.lines) == 0 {
		return nil, fmt.Errorf("the file is empty")
	}
	v, err := p.block(p.lines[0].indent)
	if err == nil && p.pos < len(p.lines) {
		err = p.errorf("unexpected indentation")
	}
	return v, err
}

type yamlLine struct {
	num, indent int
	text        string
}

type yamlParser struct {
	lines []yamlLine
	pos   int
}

var (
	yamlKeyRE  = regexp.MustCompile(`^([a-z][a-z0-9_-]*):(?: +(.*))?$`)
	yamlWordRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./+-]*$`)
)

func (p *yamlParser) errorf(format string, args ...any) error {
	return fmt.Errorf("line %d: %s", p.lines[min(p.pos, len(p.lines)-1)].num, fmt.Sprintf(format, args...))
}

// more reports whether the next line belongs to a block at indent.
func (p *yamlParser) more(indent int) bool {
	return p.pos < len(p.lines) && p.lines[p.pos].indent == indent
}

func (p *yamlParser) block(indent int) (any, error) {
	if isItem(p.lines[p.pos].text) {
		list := []any{}
		for p.more(indent) && isItem(p.lines[p.pos].text) {
			l := &p.lines[p.pos]
			rest := strings.TrimLeft(l.text[1:], " ")
			if rest == "" {
				return nil, p.errorf("a list item must start on the line of its dash")
			}
			var v any
			var err error
			if yamlKeyRE.MatchString(rest) {
				l.indent += len(l.text) - len(rest)
				l.text = rest
				v, err = p.block(l.indent)
			} else {
				v, err = p.scalar(rest)
				p.pos++
			}
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		return list, nil
	}
	m := map[string]any{}
	for p.more(indent) {
		kv := yamlKeyRE.FindStringSubmatch(p.lines[p.pos].text)
		if kv == nil {
			return nil, p.errorf("expected a key")
		}
		if _, dup := m[kv[1]]; dup {
			return nil, p.errorf("repeated key %s", kv[1])
		}
		var v any
		var err error
		if kv[2] != "" {
			v, err = p.scalar(kv[2])
			p.pos++
		} else {
			if p.pos+1 == len(p.lines) || p.lines[p.pos+1].indent <= indent {
				return nil, p.errorf("%s has no value", kv[1])
			}
			p.pos++
			v, err = p.block(p.lines[p.pos].indent)
		}
		if err != nil {
			return nil, err
		}
		m[kv[1]] = v
	}
	return m, nil
}

func isItem(s string) bool { return s == "-" || strings.HasPrefix(s, "- ") }

func (p *yamlParser) scalar(s string) (any, error) {
	switch {
	case s[0] == '"':
		var v string
		if json.Unmarshal([]byte(s), &v) != nil {
			return nil, p.errorf("bad quoted string")
		}
		return v, nil
	case s[0] == '[':
		if !strings.HasSuffix(s, "]") {
			return nil, p.errorf("a flow list must end on its line")
		}
		list := []any{}
		for _, w := range strings.Split(s[1:len(s)-1], ",") {
			if w = strings.TrimSpace(w); !yamlWordRE.MatchString(w) {
				return nil, p.errorf("a flow list may hold only plain words")
			}
			list = append(list, w)
		}
		return list, nil
	case strings.ContainsAny(s[:1], "'{}]&*!|>%@`?,-") || strings.Contains(s, ": ") || strings.HasSuffix(s, ":"):
		return nil, p.errorf("quote this value with double quotes")
	}
	return s, nil
}

// stripComment removes a # that starts the line or follows a space, outside
// double quotes.
func stripComment(s string) string {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch {
		case quoted && s[i] == '\\':
			i++
		case s[i] == '"':
			quoted = !quoted
		case s[i] == '#' && !quoted && (i == 0 || s[i-1] == ' '):
			return s[:i]
		}
	}
	return s
}
