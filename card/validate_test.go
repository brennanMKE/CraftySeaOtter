package card

import (
	"fmt"
	"strings"
	"testing"
)

func problemText(ps []Problem) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.String() + "\n")
	}
	return b.String()
}

func fields(ps []Problem) string {
	var fs []string
	for _, p := range ps {
		fs = append(fs, p.Field)
	}
	return strings.Join(fs, " ")
}

func TestParseID(t *testing.T) {
	for in, want := range map[string]ID{
		"kolonnade/portiko":                    {KindPackage, "", "kolonnade/portiko"},
		"a/.github":                            {KindPackage, "", "a/.github"},
		"acme:git.acme.internal/platform/auth": {KindPackage, "acme", "git.acme.internal/platform/auth"},
		"platforms:git/x":                      {KindPackage, "platforms", "git/x"},
		"platform:apple/cryptokit":             {KindPlatform, "", "apple/cryptokit"},
		"platform:linux/libstdc++":             {KindPlatform, "", "linux/libstdc++"},
		"stdlib:go/net/http":                   {KindStdlib, "", "go/net/http"},
		"platform/stdlib":                      {KindPackage, "", "platform/stdlib"},
	} {
		if got, err := ParseID(in); err != nil || got != want {
			t.Errorf("ParseID(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "portiko", "a/b/c", "Kolonnade/portiko", "a/", "/b", "a/..", "a/.", "-a/b", "a--b/c", "a_b/c", "a/b c", "a/b\n",
		"platform:apple", "platform:apple/a/b", "platform:../x", "platform:git.acme.internal/a/b", "stdlib:go", "stdlib:go//x", "stdlib:go/../x",
		":host/x", "acme:host", "acme:/x", "acme:host/", "acme:ho_st/x", "acme:host/../x", "acme:host:80/x", "ACME:host/x", "acme:.host/x",
		"a/" + strings.Repeat("b", 101), strings.Repeat("a", 40) + "/b", "acme:h/" + strings.Repeat("b", 255),
	} {
		if got, err := ParseID(in); err == nil {
			t.Errorf("ParseID(%q) accepted as %+v", in, got)
		}
	}
}

func TestValidate(t *testing.T) {
	const upper = "0123456789ABCDEF0123456789abcdef01234567"
	for _, tc := range []struct {
		name, kind, want string
		edit             func(*Card)
	}{
		{"kind omitted", "package", "", func(c *Card) { c.Kind = "" }},
		{"schema", "package", "schema", func(c *Card) { c.Schema = 2 }},
		{"kind", "package", "kind", func(c *Card) { c.Kind = "plugin" }},
		{"kind and id differ", "package", "package_id", func(c *Card) { c.PackageID = "stdlib:go/x" }},
		{"status", "package", "status", func(c *Card) { c.Status = "" }},
		{"stage", "package", "stage", func(c *Card) { c.Stage = "building" }},
		{"incubating", "package", "", func(c *Card) { c.Stage = StageIncubating }},
		{"name and summary", "package", "name summary", func(c *Card) { c.Name, c.Summary = "", "" }},
		{"8 keywords", "package", "", func(c *Card) { c.Keywords = strings.Fields("a b c d e f g h") }},
		{"9 keywords", "package", "keywords", func(c *Card) { c.Keywords = strings.Fields("a b c d e f g h i") }},
		{"repeated keyword", "package", "keywords[1]", func(c *Card) { c.Keywords = []string{"a", "a"} }},
		{"keyword form", "package", "keywords[0]", func(c *Card) { c.Keywords = []string{"Auth Stuff"} }},
		{"5 previous", "package", "", func(c *Card) { c.Release.Previous = previous(c, 5) }},
		{"6 previous", "package", "release.previous", func(c *Card) { c.Release.Previous = previous(c, 6) }},
		{"previous fields", "package", "release.previous[0].tag release.previous[0].commit release.previous[0].date",
			func(c *Card) { c.Release.Previous = []PreviousRelease{{}} }},
		{"no release", "package", "release", func(c *Card) { c.Release = nil }},
		{"short commit", "package", "release.commit", func(c *Card) { c.Release.Commit = "abc" }},
		{"uppercase commit", "package", "release.commit", func(c *Card) { c.Release.Commit = upper }},
		{"date offset", "package", "release.date", func(c *Card) { c.Release.Date = "2026-12-01T00:00:00+00:00" }},
		{"date fraction", "package", "release.date", func(c *Card) { c.Release.Date = "2026-12-01T00:00:00.5Z" }},
		{"http repo", "package", "repo", func(c *Card) { c.Repo = "http://github.com/a/b" }},
		{"repo user", "package", "repo", func(c *Card) { c.Repo = "https://github.com@evil.test/a/b" }},
		{"repo host only", "package", "repo", func(c *Card) { c.Repo = "https://github.com/" }},
		{"notes scheme", "package", "release.notes_url", func(c *Card) { c.Release.NotesURL = "javascript:alert(1)" }},
		{"docs path", "package", "docs.readme docs.agents", func(c *Card) { c.Docs = &Docs{Readme: "../x", Agents: "https://evil.test/x"} }},
		{"no install", "package", "", func(c *Card) { c.Install = nil }},
		{"no guidance", "package", "", func(c *Card) { c.Guidance = nil }},
		{"guidance source", "package", "guidance.source", func(c *Card) { c.Guidance.Source = "" }},
		{"related ids", "package", "depends_on_cards[0]", func(c *Card) { c.DependsOnCards = []string{"X"} }},
		{"bidi", "package", "summary", func(c *Card) { c.Summary = "a\u202eb" }},
		{"zero width", "package", "summary", func(c *Card) { c.Summary = "a\u200bb" }},
		{"replacement", "package", "summary", func(c *Card) { c.Summary = "a\ufffdb" }},
		{"newline outside example", "package", "guidance.use_when[0]", func(c *Card) { c.Guidance.UseWhen[0] = "a\nb" }},
		{"upstream on public card", "package", "upstream", func(c *Card) { c.Upstream = "a/b" }},
		{"company fork inherits summary", "package", "", func(c *Card) {
			c.PackageID, c.Upstream, c.Summary = "acme:git.acme.internal/forks/portiko", "kolonnade/portiko", ""
		}},
		{"private upstream", "package", "upstream", func(c *Card) {
			c.PackageID, c.Upstream = "acme:git.acme.internal/forks/portiko", "acme:git.acme.internal/x"
		}},
		{"built-in fields on package", "package", "vendor docs_url use availability distro_packages source_index", func(c *Card) {
			b := load(t, "platform")
			c.Vendor, c.DocsURL, c.Use, c.Availability, c.SourceIndex = b.Vendor, b.DocsURL, b.Use, b.Availability, b.SourceIndex
			c.DistroPackages = map[string]string{"debian": "x"}
		}},
		{"package fields on built-in", "platform",
			"guidance.source repo upstream stage docs install release maintainers guidance.written_for_release", func(c *Card) {
				p := load(t, "package")
				c.Repo, c.Upstream, c.Stage, c.Docs, c.Install = p.Repo, "a/b", p.Stage, p.Docs, p.Install
				c.Release, c.Maintainers, c.Guidance = p.Release, p.Maintainers, p.Guidance
			}},
		{"vendor differs", "platform", "vendor", func(c *Card) { c.Vendor = "microsoft" }},
		{"no source index", "stdlib", "source_index", func(c *Card) { c.SourceIndex = nil }},
		{"availability", "platform", "availability.macos.introduced availability.macos.deprecated availability.macos.replaced_by", func(c *Card) {
			c.Availability = map[string]Availability{"macos": {Deprecated: "?", ReplacedBy: "a/b"}}
		}},
		{"replaced by", "platform", "", func(c *Card) {
			c.Availability["macos"] = Availability{Introduced: "10.0", Deprecated: "10.15", ReplacedBy: "platform:apple/x"}
		}},
		{"map keys", "platform", `availability."\n" distro_packages."\u202e"`, func(c *Card) {
			c.Availability = map[string]Availability{"\n": {Introduced: "1"}}
			c.DistroPackages = map[string]string{"\u202e": "x"}
		}},
		{"link only", "platform", "", func(c *Card) { c.Use = []Use{{Lang: "c", Link: "-lsecret-1"}} }},
		{"empty use", "platform", "use[0]", func(c *Card) { c.Use = []Use{{Lang: "c"}} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := load(t, tc.kind)
			tc.edit(c)
			if ps := c.Validate(); fields(ps) != tc.want {
				t.Errorf("got problems in %q, want %q:\n%s", fields(ps), tc.want, problemText(ps))
			}
		})
	}
	if ps := new(Card).Validate(); len(ps) < 6 {
		t.Errorf("empty card has only %d problems", len(ps))
	}
}

func previous(c *Card, n int) []PreviousRelease {
	var ps []PreviousRelease
	for i := range n {
		ps = append(ps, PreviousRelease{fmt.Sprintf("v0.%d.0", i), c.Release.Commit, c.Release.Date})
	}
	return ps
}

func TestSizeCap(t *testing.T) {
	c := load(t, "package")
	b, err := c.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	c.Summary += strings.Repeat("x", MaxSize-len(b))
	if ps := c.Validate(); ps != nil {
		t.Errorf("card of exactly %d bytes refused: %v", MaxSize, ps)
	}
	c.Summary += "x"
	if ps := c.Validate(); len(ps) != 1 || !strings.Contains(ps[0].Message, "8193 bytes") {
		t.Errorf("card of 8193 bytes: got %v", ps)
	}
}

func TestInvisibleCharacters(t *testing.T) {
	for _, r := range []rune{0x034F, 0x115F, 0x17B4, 0x3164, 0xFFA0, 0xE0080, 0xE0FFF} {
		c := load(t, "package")
		c.Summary = "a" + string(r) + "b"
		if ps := c.Validate(); len(ps) != 1 {
			t.Errorf("%U: %v", r, ps)
		}
		if md, err := c.Markdown(); err != nil || strings.ContainsRune(string(md), r) {
			t.Errorf("%U is in the Markdown, %v", r, err)
		}
	}
}

func TestModuleOnTheReposHost(t *testing.T) {
	for module, ok := range map[string]bool{
		"github.com/x/y": false, "GitHub.com/x/y": false, "github.com": false, "github.com/Kolonnade": false,
		"github.com/Kolonnade/Portiko/v2": true, "go.example.com/portiko": true,
	} {
		c := load(t, "package")
		c.Install = []Install{{Ecosystem: "go", Command: "go get " + module + "@v1.5.0", Module: module}}
		if ps := c.CheckInstall(nil); (len(ps) == 0) != ok {
			t.Errorf("%s: %v, want ok=%v", module, ps, ok)
		}
	}
}
