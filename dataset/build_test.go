package dataset

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

func TestParseDefinition(t *testing.T) {
	const spec = `id: swift-macos
title: Swift on macOS
query: "lang:swift AND platform:macos"
include_status: [active, deprecated]
base_schedule: { week_of_month: 2, weekday: tue }
visibility: public
`
	d := must(ParseDefinition([]byte(spec)))(t)
	if d.ID != "swift-macos" || d.BaseSchedule != (Schedule{2, "tue"}) || len(d.IncludeStatus) != 2 {
		t.Errorf("got %+v", d)
	}
	for _, r := range [][2]string{
		{"id: swift-macos", "id: ../x"},
		{"title: Swift on macOS", "titel: x"},
		{"platform:macos", "stars:9"},
		{"deprecated]", "gone]"},
		{"week_of_month: 2", "week_of_month: 5"},
		{"weekday: tue", "weekday: tuesday"},
		{"visibility: public\n", ""},
		{"visibility: public", "visibility: private"}, // needs a company's id
		{"id: swift-macos", "id: acme/swift-macos"},   // and the other way round
		{"visibility: public\n", "visibility: public\n---\nid: x\n"},
	} {
		if _, err := ParseDefinition([]byte(strings.Replace(spec, r[0], r[1], 1))); err == nil {
			t.Errorf("accepted %q", r[1])
		}
	}
}

func TestQuery(t *testing.T) {
	c := pkg("a", "x")
	for q, want := range map[string]bool{
		"lang:go": true, "lang:go AND platform:linux": true, "lang:go AND platform:linux AND platform:macos": true,
		"lang:go AND platform:windows": false, "lang:swift": false, "runtime:server": false,
	} {
		if got := must(ParseQuery(q))(t).Match(c); got != want {
			t.Errorf("%s: %v", q, got)
		}
	}
	for _, q := range []string{"", "lang", "lang:", "lang:Go", "AND", "lang:go AND", "lang:go platform:linux", "lang:go OR lang:c", "NOT lang:go", "(lang:go)", "lang:go and lang:c", "stars:5"} {
		if _, err := ParseQuery(q); err == nil {
			t.Errorf("accepted %q", q)
		}
	}
	if (Query{}).Match(c) || must(ParseQuery("lang:go"))(t).Match(&card.Card{}) {
		t.Error("an empty query or an untagged card matched")
	}
}

func TestSelect(t *testing.T) {
	yanked, other := pkg("yanked", "x"), pkg("other", "x")
	yanked.Status = card.StatusYanked
	other.Tags = &card.Tags{Lang: []string{"swift"}}
	s := snap(t, pkg("b", "x"), yanked, other, pkg("a", "x"))
	if len(s.Entries) != 2 || s.Entries[0].PackageID != "acme/a" || s.Entries[1].PackageID != "acme/b" {
		t.Errorf("entries %+v", s.Entries)
	}
	if got, want := string(s.Files[SignalsFile]), "{\"package_id\":\"acme/a\",\"stars\":3}\n{\"package_id\":\"acme/b\",\"stars\":0}\n"; got != want {
		t.Errorf("signals %q", got)
	}

	private := pkg("secret", "x")
	private.PackageID = "acme:git.example.com/secret"
	private.Repo = "https://git.example.com/secret"
	private.Install = nil
	private.Release.NotesURL = "https://git.example.com/secret/releases/v1.0.0"
	if ps := private.Validate(); len(ps) > 0 {
		t.Fatal(ps)
	}
	d := goLinux()
	if _, err := d.Select([]*card.Card{private}, nil); err == nil || !strings.Contains(err.Error(), "private card") {
		t.Errorf("a private card in a public dataset: %v", err)
	}
	d.ID, d.Visibility = "acme/platform", Private
	if _, err := d.Select([]*card.Card{private}, nil); err != nil {
		t.Error(err)
	}
	for _, id := range []string{"beta/platform", "acme-2/platform"} {
		d.ID = id
		if _, err := d.Select([]*card.Card{private}, nil); err == nil || !strings.Contains(err.Error(), "may hold only ids") {
			t.Errorf("a card of acme in %s: %v", id, err)
		}
	}
	d.ID = "acme/platform"
	if _, err := d.Select([]*card.Card{private, pkg("a", "x")}, nil); err == nil || !strings.Contains(err.Error(), "may hold only ids") {
		t.Errorf("a public card in a company's dataset: %v", err)
	}

	for name, f := range map[string]func() (*Snapshot, error){
		"two cards for a package": func() (*Snapshot, error) {
			return goLinux().Select([]*card.Card{pkg("a", "1"), pkg("a", "2")}, nil)
		},
		"invalid card": func() (*Snapshot, error) { return goLinux().Select([]*card.Card{{}}, nil) },
		"unknown file": func() (*Snapshot, error) {
			return goLinux().Select(nil, map[string][]byte{"../x": nil})
		},
		"index supplied": func() (*Snapshot, error) {
			return goLinux().Select(nil, map[string][]byte{IndexFile: nil})
		},
		"repeated signals": func() (*Snapshot, error) {
			return goLinux().Select(nil, map[string][]byte{SignalsFile: []byte("{\"package_id\":\"a/b\"}\n{\"package_id\":\"a/b\"}\n")})
		},
	} {
		if _, err := f(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSelectChecksVocabulary(t *testing.T) {
	try := func(name, text string) error {
		_, err := goLinux().Select(nil, map[string][]byte{name: []byte(text)})
		return err
	}
	for _, bad := range [][2]string{
		{KeywordsFile, "keywords: {"}, {KeywordsFile, "keywords: 5"}, {KeywordsFile, "words: []"}, {KeywordsFile, "schema: 1\nkeyword: []"}, {KeywordsFile, "- auth"},
		{KeywordsFile, "- keyword: Not A Name"}, {KeywordsFile, "- { keyword: a, parent: '../x' }"}, {KeywordsFile, "- keyword: auth\n#" + strings.Repeat("x", 1<<20)},
		{ModulesFile, "modules: *nope"}, {ModulesFile, "- { module: '' }"},
		{BlueprintsFile, "\t- id: x"}, {BlueprintsFile, "- { id: x, modules: [{ module: auth, stage: attic }] }"}, {BlueprintsFile, "- { id: x, modules: [auth] }"},
	} {
		if err := try(bad[0], bad[1]); err == nil || !strings.Contains(err.Error(), bad[0]) {
			t.Errorf("%s %.40q: %v", bad[0], bad[1], err)
		}
	}
	for _, name := range []string{"keywords", "modules", "blueprints"} {
		data, err := os.ReadFile("../ledger/vocab/" + name + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		if err := try(name+".yaml", string(data)); err != nil {
			t.Errorf("the ledger's own file: %v", err)
		}
		for _, empty := range []string{"", "# nothing\n", "schema: 1\n", "schema: 1\n" + name + ": []\n"} {
			if err := try(name+".yaml", empty); err != nil {
				t.Errorf("no entries, %q: %v", empty, err)
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	var cards []*card.Card
	for _, n := range strings.Split("abcdefghijklmnopqrstuvwxyz", "") {
		cards = append(cards, pkg(n, "one"))
	}
	files := testFiles(cards...)
	base := must(goLinux().Select(cards[:20], files))(t)
	cards[3] = pkg("d", "two")
	cur := must(goLinux().Select(cards[2:], files))(t)
	b1, d1 := must(base.Base())(t), must(Delta(base, cur, nil))(t)
	for range 10 {
		c := slices.Clone(cards[2:])
		slices.Reverse(c)
		cur := must(goLinux().Select(c, maps.Clone(files)))(t)
		if !bytes.Equal(must(base.Base())(t), b1) || !bytes.Equal(must(Delta(base, cur, nil))(t), d1) {
			t.Fatal("equal input gave different bytes")
		}
	}
}

func TestCompact(t *testing.T) {
	base := snap(t, pkg("a", "1"), pkg("b", "1"), pkg("c", "1"))
	cur := snap(t, pkg("b", "2"), pkg("c", "1"), pkg("d", "1"))
	cur.Files[KeywordsFile] = []byte("- keyword: changed\n")
	b, d := must(base.Base())(t), must(Delta(base, cur, nil))(t)

	got := must(Compact(bytes.NewReader(b), bytes.NewReader(d)))(t)
	if !bytes.Equal(got, must(cur.Base())(t)) {
		t.Error("base + delta differs from a base built from the current content")
	}
	if !bytes.Equal(must(Compact(bytes.NewReader(b), nil))(t), b) {
		t.Error("compacting a base alone changed it")
	}
}

func TestDeltaContents(t *testing.T) {
	base := snap(t, pkg("a", "1"), pkg("b", "1"), pkg("c", "1"), pkg("d", "1"), pkg("e", "1"))
	yanked, moved := pkg("b", "1"), pkg("c", "1")
	yanked.Status = card.StatusYanked
	moved.Tags = &card.Tags{Lang: []string{"swift"}}
	cur := snap(t, pkg("a", "2"), yanked, moved, pkg("new", "1"))
	d := must(Delta(base, cur, map[string]Removal{"acme/d": {"renamed", "now acme/dd"}}))(t)

	a := must(unpack(bytes.NewReader(d), append([]string{changesFile}, extraFiles...), defaultLimits))(t)
	var got []change
	eachLine(a.files[changesFile], func(l []byte) error {
		var c change
		got = append(got, c)
		return json.Unmarshal(l, &got[len(got)-1])
	})
	want := []change{
		{Op: "upsert", PackageID: "acme/a", Card: cur.Entries[0].CardHash},
		{Op: "tombstone", PackageID: "acme/b", Status: "yanked", Reason: "status is yanked"},
		{Op: "tombstone", PackageID: "acme/c", Status: "unlisted", Reason: "no longer matches the dataset's query"},
		{Op: "tombstone", PackageID: "acme/d", Status: "renamed", Reason: "now acme/dd"},
		{Op: "tombstone", PackageID: "acme/e", Status: "removed", Reason: "no longer in the registry"},
		{Op: "upsert", PackageID: "acme/new", Card: cur.Entries[1].CardHash},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("changes %+v", got)
	}
	if len(a.cards) != 2 {
		t.Errorf("%d cards, want only the 2 new versions", len(a.cards))
	}
	if _, ok := a.files[KeywordsFile]; ok {
		t.Error("an unchanged vocabulary was sent")
	}
	if _, ok := a.files[SignalsFile]; !ok {
		t.Error("signals were not sent")
	}

	delete(cur.Files, KeywordsFile)
	if _, err := Delta(base, cur, nil); err == nil {
		t.Error("accepted a vocabulary that disappeared")
	}
	if _, err := Delta(base, snap(t), map[string]Removal{"acme/a": {"removed", "a\nb"}}); err == nil {
		t.Error("accepted a reason with a newline")
	}
}

// A newer registry may add card fields. Hashes and compaction use the stored
// bytes, so they survive.
func TestUnknownCardFieldSurvives(t *testing.T) {
	raw := `{"added_later":"x","package_id":"acme/a","status":"active"}`
	h := hashHex([]byte(raw))
	b := rawArchive(t, "", file(IndexFile, `{"package_id":"acme/a","card_hash":"`+h+`"}`), file(CardPath(h), raw))
	s := must(ReadBase(bytes.NewReader(must(Compact(bytes.NewReader(b), nil))(t))))(t)
	if string(s.Cards[h]) != raw {
		t.Errorf("card became %s", s.Cards[h])
	}
}

func TestHostileArchives(t *testing.T) {
	raw := must(pkg("a", "1").Canonical())(t)
	h := hashHex(raw)
	index := file(IndexFile, `{"package_id":"acme/a","card_hash":"`+h+`"}`)
	good := file(CardPath(h), string(raw))
	if _, err := ReadBase(bytes.NewReader(rawArchive(t, "", index, good))); err != nil {
		t.Fatal(err)
	}
	future := rawArchive(t, "", index, good, file("someday.jsonl", "{}"))
	if s, err := ReadBase(bytes.NewReader(future)); err != nil {
		t.Errorf("a file from a newer registry: %v", err)
	} else if b := must(s.Base())(t); bytes.Contains(b, []byte("someday")) {
		t.Error("the unknown file was kept")
	}
	typed := func(typ byte, name, link string) entry {
		return entry{Header: tar.Header{Typeflag: typ, Name: name, Linkname: link}}
	}
	pax := file(SignalsFile, "")
	pax.PAXRecords = map[string]string{"VENDOR.x": "y"}
	big := strings.Repeat(" ", card.MaxSize+1)
	small := limits{unpacked: 64 << 10, file: 32 << 10, cards: 1}
	raw2 := must(pkg("b", "1").Canonical())(t)
	for name, b := range map[string][]byte{
		"traversal":         rawArchive(t, "", index, good, file("../evil", "x")),
		"card traversal":    rawArchive(t, "", index, good, file("cards/../../evil.json", "x")),
		"absolute":          rawArchive(t, "", index, good, file("/etc/evil", "x")),
		"unexpected":        rawArchive(t, "", index, good, file("manifest.json", "x")),
		"dot prefix":        rawArchive(t, "", index, good, file("./"+SignalsFile, "")),
		"uppercase hash":    rawArchive(t, "", index, file("cards/"+strings.ToUpper(h)+".json", string(raw))),
		"symlink":           rawArchive(t, "", index, good, typed(tar.TypeSymlink, SignalsFile, "/etc/passwd")),
		"hard link":         rawArchive(t, "", index, good, typed(tar.TypeLink, SignalsFile, IndexFile)),
		"directory":         rawArchive(t, "", index, good, typed(tar.TypeDir, "cards/", "")),
		"device":            rawArchive(t, "", index, good, typed(tar.TypeChar, SignalsFile, "")),
		"pax records":       rawArchive(t, "", index, good, pax),
		"duplicate file":    rawArchive(t, "", index, index, good),
		"duplicate card":    rawArchive(t, "", index, good, good),
		"wrong card bytes":  rawArchive(t, "", index, file(CardPath(h), string(raw)+" ")),
		"oversized card":    rawArchive(t, "", index, file(CardPath(hashHex([]byte(big))), big)),
		"oversized file":    rawArchive(t, "", index, good, file(GapsFile, strings.Repeat("\n", 33<<10))),
		"bomb":              rawArchive(t, "", index, good, file(GapsFile, strings.Repeat("\n", 30<<10)), file(SharedFile, strings.Repeat("\n", 30<<10)), file(SurveysFile, strings.Repeat("\n", 30<<10))),
		"unknown bomb":      rawArchive(t, "", index, good, file("someday.jsonl", strings.Repeat("\n", 65<<10))),
		"bomb after end":    rawArchive(t, strings.Repeat("\x00", 1<<20), index, good),
		"trailing data":     rawArchive(t, "x", index, good),
		"too many cards":    rawArchive(t, "", index, good, file(CardPath(hashHex(raw2)), string(raw2))),
		"card not in index": rawArchive(t, "", file(IndexFile, ""), good),
		"index lies":        rawArchive(t, "", file(IndexFile, `{"package_id":"acme/z","card_hash":"`+h+`"}`), good),
		"card missing":      rawArchive(t, "", index),
		"no index":          rawArchive(t, "", good),
		"changes in base":   rawArchive(t, "", index, good, file(changesFile, "")),
		"not zstd":          []byte("hello"),
		"empty":             nil,
		"truncated":         rawArchive(t, "", index, good)[:60],
	} {
		if _, err := readBase(bytes.NewReader(b), small); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}

	s := snap(t, pkg("a", "1"))
	up := `{"op":"upsert","package_id":"acme/a","card":"` + h + `"}`
	for name, b := range map[string][]byte{
		"no changes":        rawArchive(t, ""),
		"index in delta":    rawArchive(t, "", file(changesFile, ""), index),
		"unknown op":        rawArchive(t, "", file(changesFile, `{"op":"drop","package_id":"acme/a"}`)),
		"repeated package":  rawArchive(t, "", file(changesFile, up+"\n"+up), good),
		"card for another":  rawArchive(t, "", file(changesFile, strings.Replace(up, "acme/a", "acme/b", 1)), good),
		"card not named":    rawArchive(t, "", file(changesFile, ""), good),
		"card not included": rawArchive(t, "", file(changesFile, up)),
	} {
		if _, err := s.Apply(bytes.NewReader(b)); !errors.Is(err, ErrCorrupt) {
			t.Errorf("delta, %s: %v", name, err)
		}
	}
	if _, err := os.Stat("../evil"); err == nil {
		t.Error("wrote outside")
	}
}

func TestManifest(t *testing.T) {
	key, other := newKey(t), newKey(t)
	m := NewManifest("go-linux", 7, t0, 3, NewBaseRef("go-linux", "2026-12", []byte("b")), NewDeltaRef("go-linux", "2026-12", 17, []byte("d")))
	raw := must(Sign(m, key))(t)
	got := must(Open(raw, pubs(other, key)))(t)
	if !reflect.DeepEqual(*got, m) {
		t.Errorf("got %+v", got)
	}
	if got.Delta.Path != "datasets/go-linux/delta/2026-12-17.tar.zst" || got.Base.Path != "datasets/go-linux/base/2026-12.tar.zst" {
		t.Errorf("paths %q %q", got.Base.Path, got.Delta.Path)
	}
	// The file is canonical: sorted keys and no whitespace.
	var v map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	if again := must(json.Marshal(v))(t); !bytes.Equal(again, raw) {
		t.Errorf("not canonical:\n%s\n%s", raw, again)
	}

	if _, err := Open(raw, pubs(other)); !errors.Is(err, ErrSignature) {
		t.Errorf("wrong key: %v", err)
	}
	if _, err := Open(raw, nil); !errors.Is(err, ErrSignature) {
		t.Errorf("no keys: %v", err)
	}
	for i := range raw {
		b := bytes.Clone(raw)
		b[i] ^= 1
		if _, err := Open(b, pubs(key)); !errors.Is(err, ErrSignature) {
			t.Fatalf("byte %d changed: %v", i, err)
		}
	}
	for _, b := range [][]byte{nil, []byte("{}"), append(bytes.Clone(raw), '\n'), append([]byte(" "), raw...), raw[:len(raw)-1]} {
		if _, err := Open(b, pubs(key)); !errors.Is(err, ErrSignature) {
			t.Errorf("%.20q: %v", b, err)
		}
	}

	for name, edit := range map[string]func(*Manifest){
		"traversal":     func(m *Manifest) { m.Base.Path = "../x" },
		"absolute path": func(m *Manifest) { m.Base.Path = "/x" },
		"url":           func(m *Manifest) { m.Base.Path = "https://example.com/x" },
		"dataset":       func(m *Manifest) { m.Dataset = "a/b/c" },
		"base id":       func(m *Manifest) { m.Base.ID = ".." },
		"hash":          func(m *Manifest) { m.Base.SHA256 = "x" },
		"size":          func(m *Manifest) { m.Base.Bytes = maxArchive + 1 },
		"seq":           func(m *Manifest) { m.Delta = &DeltaRef{Bytes: 1, Path: "x", SHA256: m.Base.SHA256} },
		"serial":        func(m *Manifest) { m.Serial = 0 },
		"never valid":   func(m *Manifest) { m.ExpiresAt = m.GeneratedAt },
	} {
		bad := m
		edit(&bad)
		if _, err := Sign(bad, key); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
}
