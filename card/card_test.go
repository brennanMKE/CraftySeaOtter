package card

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

var kinds = []string{"package", "platform", "stdlib"}

var testPolicy = Policy{Keywords: []string{"auth", "passkeys", "oidc", "crypto", "hashing", "signing", "networking"}}

func load(t testing.TB, name string) *Card {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func hash(t testing.TB, c *Card) string {
	t.Helper()
	h, err := c.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestGolden(t *testing.T) {
	for _, name := range kinds {
		t.Run(name, func(t *testing.T) {
			c := load(t, name)
			if ps := c.Validate(); ps != nil {
				t.Errorf("Validate: %v", ps)
			}
			if ps := c.Check(testPolicy); ps != nil {
				t.Errorf("Check: %v", ps)
			}
			md, err := c.Markdown()
			if err != nil {
				t.Fatal(err)
			}
			for ext, got := range map[string][]byte{".sha256": []byte(hash(t, c) + "\n"), ".md": md} {
				path := filepath.Join("testdata", name+ext)
				if *update {
					if err := os.WriteFile(path, got, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("%s differs from the golden file; got:\n%s", path, got)
				}
			}
		})
	}
}

func TestCanonical(t *testing.T) {
	c := &Card{Schema: 1, Name: "a<b>&\u2028é\"\\\b\t\n\f\r\x01", Summary: "s", Kind: KindPackage,
		Stage: StageEstablished, Keywords: []string{}, Docs: &Docs{}, Tags: &Tags{Lang: []string{"swift", "go"}}}
	got, err := c.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"name":"a<b>&` + "\u2028é" + `\"\\\b\t\n\f\r\u0001","schema":1,"summary":"s","tags":{"lang":["swift","go"]}}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	for _, bad := range []*Card{{Name: "\xff"}, {DistroPackages: map[string]string{"\xff": "x"}}} {
		if _, err := bad.Canonical(); err == nil {
			t.Error("Canonical accepted invalid UTF-8")
		}
		if _, err := bad.Markdown(); err == nil {
			t.Error("Markdown accepted invalid UTF-8")
		}
		if !strings.Contains(problemText(bad.Validate()), "not valid UTF-8") {
			t.Error("Validate accepted invalid UTF-8")
		}
	}
}

// reversed writes v as JSON with keys in reverse order and extra whitespace.
func reversed(b *strings.Builder, v any) {
	switch v := v.(type) {
	case map[string]any:
		b.WriteString("{ ")
		keys := sortedKeys(v)
		for i := len(keys) - 1; i >= 0; i-- {
			k, _ := json.Marshal(keys[i])
			b.Write(k)
			b.WriteString(" :\n")
			reversed(b, v[keys[i]])
			if i > 0 {
				b.WriteString(" , ")
			}
		}
		b.WriteString(" }")
	case []any:
		b.WriteString("[")
		for i, e := range v {
			if i > 0 {
				b.WriteString(",\t")
			}
			reversed(b, e)
		}
		b.WriteString("]")
	default:
		s, _ := json.Marshal(v)
		b.Write(s)
	}
}

func TestHashIgnoresKeyOrder(t *testing.T) {
	for _, name := range kinds {
		data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		reversed(&b, v)
		c, err := Decode([]byte(b.String()))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := hash(t, c), hash(t, load(t, name)); got != want {
			t.Errorf("%s: hash %s after reordering keys, want %s", name, got, want)
		}
	}
}

func TestDecodeRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"unknown field":        `{"schema":1,"stars":5}`,
		"unknown nested field": `{"release":{"tag":"v1","sha":"x"}}`,
		"wrong case":           `{"Schema":1}`,
		"folded letter":        `{"\u017fchema":1}`,
		"repeated key":         `{"name":"a","name":"b"}`,
		"repeated map key":     `{"distro_packages":{"debian":"a","debian":"b"}}`,
		"null field":           `{"release":null}`,
		"null element":         `{"keywords":[null]}`,
		"null card":            `null`,
		"float schema":         `{"schema":1.0}`,
		"string schema":        `{"schema":"1"}`,
		"trailing data":        `{"schema":1} {}`,
		"trailing garbage":     `{"schema":1}x`,
		"array":                `[]`,
		"empty":                ``,
		"invalid UTF-8":        "{\"name\":\"\xff\"}",
		"too large":            `{"schema":1}` + strings.Repeat(" ", MaxInput),
	} {
		if c, err := Decode([]byte(in)); err == nil {
			t.Errorf("%s: accepted as %+v", name, c)
		}
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, name := range kinds {
		data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte("{\"name\":\"``` \\ud800 \\u202e\\r\\n# x\",\"guidance\":{\"integration\":{\"minimal_example\":\"````\\n\\u0000\"}}}"))
	f.Add([]byte(`{"availability":{"x":{}},"install":[{}],"docs":{},"schema":-0}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Decode(data)
		if err != nil {
			return
		}
		b, err := c.Canonical()
		if err != nil {
			t.Fatalf("decoded card has no canonical form: %v", err)
		}
		if !json.Valid(b) {
			t.Fatalf("not JSON: %s", b)
		}
		again, err := Decode(b)
		if err != nil {
			t.Fatalf("canonical form does not decode: %v\n%s", err, b)
		}
		if !reflect.DeepEqual(c.tree(), again.tree()) {
			t.Fatalf("card changed in a round trip:\n%s", b)
		}
		if b2, _ := again.Canonical(); !bytes.Equal(b, b2) {
			t.Fatalf("canonical form is not stable:\n%s\n%s", b, b2)
		}
		md, err := c.Markdown()
		if err != nil {
			t.Fatal(err)
		}
		checkMarkdown(t, string(md))
		c.Validate()
		c.Check(Policy{})
	})
}
