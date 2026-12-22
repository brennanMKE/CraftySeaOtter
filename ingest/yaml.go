package ingest

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"gopkg.in/yaml.v3"
)

const maxYAMLDepth = 8

// parseYAML reads one YAML document that is a mapping. Its values are strings,
// lists and mappings: a scalar such as 1.10 or yes keeps its spelling. Anchors
// and aliases, null, repeated keys and non-string keys are refused, so a small
// file can't expand and two readers can't differ about it.
func parseYAML(data []byte) (map[string]any, error) {
	if len(data) > maxFile {
		return nil, fmt.Errorf("yaml: larger than %d bytes", maxFile)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err == io.EOF {
		return nil, errors.New("yaml: the file is empty")
	} else if err != nil {
		return nil, err
	}
	if err := dec.Decode(new(yaml.Node)); err != io.EOF {
		return nil, errors.New("yaml: more than one document")
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("yaml: the file must be a mapping")
	}
	v, err := yamlValue(doc.Content[0], 0)
	if err != nil {
		return nil, err
	}
	return v.(map[string]any), nil
}

func yamlValue(n *yaml.Node, depth int) (any, error) {
	refuse := func(why string) (any, error) { return nil, fmt.Errorf("yaml: line %d: %s", n.Line, why) }
	if depth > maxYAMLDepth {
		return refuse("nested too deeply")
	}
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return refuse("anchors and aliases are not allowed")
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if n.ShortTag() == "!!null" {
			return refuse("null is not allowed; leave the key out")
		}
		if n.Style&yaml.TaggedStyle != 0 {
			return refuse("tags are not allowed")
		}
		return n.Value, nil
	case yaml.SequenceNode:
		l := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			if c.Kind == yaml.MappingNode {
				n = c
				return refuse("a list item with a colon and a space needs quotes")
			}
			v, err := yamlValue(c, depth+1)
			if err != nil {
				return nil, err
			}
			l = append(l, v)
		}
		return l, nil
	case yaml.MappingNode:
		m := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" || k.Anchor != "" {
				return refuse("keys must be plain strings")
			}
			if _, ok := m[k.Value]; ok {
				n = k
				return refuse("the key is repeated")
			}
			v, err := yamlValue(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			m[k.Value] = v
		}
		return m, nil
	}
	return refuse("unexpected content")
}
