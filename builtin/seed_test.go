package builtin

import (
	"reflect"
	"testing"
)

func TestParseSeed(t *testing.T) {
	s, err := ParseSeed([]byte(`# comment
vendor: apple
modules:
  auth:
    - name: cryptokit # trailing
      keywords: [crypto, hashing]
      guidance:
        check: builtin/checks/cryptokit
        avoid_when:
          - "A \"quoted\" # not a comment: text"
          - plain text, with a comma
  ui:
    - name: appkit
      keywords: [ui]
`))
	if err != nil {
		t.Fatal(err)
	}
	es := s.Entries()
	if len(es) != 2 || es[0].Name != "appkit" || es[1].Name != "cryptokit" {
		t.Fatalf("entries = %+v", es)
	}
	if want := []string{"crypto", "hashing"}; !reflect.DeepEqual(es[1].Keywords, want) {
		t.Errorf("keywords = %q, want %q", es[1].Keywords, want)
	}
	want := []string{`A "quoted" # not a comment: text`, "plain text, with a comma"}
	if got := es[1].Guidance.AvoidWhen; !reflect.DeepEqual(got, want) {
		t.Errorf("avoid_when = %q, want %q", got, want)
	}
}

func TestParseSeedRefuses(t *testing.T) {
	entry := "modules:\n  ui:\n    - name: a\n      keywords: [ui]\n"
	for name, in := range map[string]string{
		"empty":                    "# nothing\n",
		"no vendor or lang":        entry,
		"both vendor and lang":     "vendor: apple\nlang: go\n" + entry,
		"unknown field":            "vendor: apple\nextra: x\n" + entry,
		"repeated key":             "vendor: apple\nvendor: apple\n" + entry,
		"repeated name":            "vendor: apple\n" + entry + "    - name: a\n      keywords: [ui]\n",
		"no keywords":              "vendor: apple\nmodules:\n  ui:\n    - name: a\n",
		"guidance without a check": "vendor: apple\n" + entry + "      guidance:\n        use_when:\n          - \"x\"\n",
		"second document":          "vendor: apple\n" + entry + "---\nvendor: apple\n",
		"sdk module, no summary":   "vendor: apple\n" + entry + "      sdk_module: SQLite3\n",
		"sdk module for go":        "lang: go\n" + entry + "      sdk_module: SQLite3\n      summary: x\n",
	} {
		if _, err := ParseSeed([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
