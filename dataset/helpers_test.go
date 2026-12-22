package dataset

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store"
	"github.com/Kolonnade/Poikile/store/memory"
	"github.com/klauspost/compress/zstd"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

const testBucket = "datasets-test"

var t0 = time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, k, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pubs(ks ...ed25519.PrivateKey) []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, k := range ks {
		out = append(out, k.Public().(ed25519.PublicKey))
	}
	return out
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// pkg makes a valid Go-on-Linux card. The summary sets versions apart.
func pkg(name, summary string) *card.Card {
	return &card.Card{
		Schema: 1, PackageID: "acme/" + name, Name: name, Summary: summary,
		Repo: "https://github.com/acme/" + name, License: "MIT", Status: card.StatusActive,
		Tags:     &card.Tags{Lang: []string{"go"}, Platform: []string{"linux", "macos"}},
		Keywords: []string{"auth"},
		Install:  []card.Install{{Ecosystem: "go", Command: "go get github.com/acme/" + name + "@v1.0.0"}},
		Release:  &card.Release{Tag: "v1.0.0", Commit: strings.Repeat("a", 40), Date: "2026-12-01T00:00:00Z", NotesURL: "https://github.com/acme/" + name + "/releases/tag/v1.0.0"},
	}
}

func goLinux() *Definition {
	return &Definition{ID: "go-linux", Title: "Go on Linux", Query: "lang:go AND platform:linux",
		BaseSchedule: Schedule{1, "mon"}, Visibility: Public}
}

func testFiles(cards ...*card.Card) map[string][]byte {
	var sig strings.Builder
	for i, c := range cards {
		fmt.Fprintf(&sig, "{\"package_id\":%q, \"stars\":%d}\n", c.PackageID, i)
	}
	return map[string][]byte{
		SignalsFile: []byte(sig.String()), KeywordsFile: []byte("- keyword: auth\n"),
		ModulesFile: []byte("- module: auth\n"), BlueprintsFile: []byte("- id: cli\n"),
	}
}

func snap(t *testing.T, cards ...*card.Card) *Snapshot {
	t.Helper()
	return must(goLinux().Select(cards, testFiles(cards...)))(t)
}

// registry publishes one dataset to a memory provider and serves it.
type registry struct {
	t       *testing.T
	p       store.Provider
	key     ed25519.PrivateKey
	serial  int64
	now     time.Time
	baseID  string
	base    *Snapshot
	baseRef BaseRef
	seq     int
	fetched []string
	mangle  func(path string, data []byte) []byte
}

func newRegistry(t *testing.T) *registry {
	p := memory.New()
	if err := p.EnsureBucket(context.Background(), testBucket, bucket.Baseline("https://example.com")); err != nil {
		t.Fatal(err)
	}
	return &registry{t: t, p: p, key: newKey(t), now: t0}
}

func (r *registry) publish(m Manifest, base, delta []byte, cards map[string][]byte) {
	r.t.Helper()
	raw := must(Sign(m, r.key))(r.t)
	err := Publish(context.Background(), r.p, testBucket, pubs(r.key), Release{Manifest: raw, Base: base, Delta: delta, Cards: cards})
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *registry) publishBase(id string, cards ...*card.Card) {
	r.t.Helper()
	s := snap(r.t, cards...)
	b := must(s.Base())(r.t)
	r.serial++
	r.baseID, r.base, r.baseRef, r.seq = id, s, NewBaseRef("go-linux", id, b), 0
	r.publish(NewManifest("go-linux", r.serial, r.now, len(s.Entries), r.baseRef, nil), b, nil, s.Cards)
}

func (r *registry) publishDelta(cards ...*card.Card) {
	r.t.Helper()
	s := snap(r.t, cards...)
	d := must(Delta(r.base, s, nil))(r.t)
	r.serial++
	r.seq++
	r.publish(NewManifest("go-linux", r.serial, r.now, len(s.Entries), r.baseRef, NewDeltaRef("go-linux", r.baseID, r.seq, d)), nil, d, nil)
}

func (r *registry) Fetch(ctx context.Context, path string) (io.ReadCloser, error) {
	r.fetched = append(r.fetched, path)
	body, _, err := r.p.Get(ctx, testBucket, path)
	if err != nil || r.mangle == nil {
		return body, err
	}
	defer body.Close()
	b, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(r.mangle(path, b))), nil
}

func (r *registry) options(root string) SyncOptions {
	return SyncOptions{Root: root, Dataset: "go-linux", From: r, Trusted: pubs(r.key), Now: r.now}
}

func (r *registry) sync(root string) *SyncResult {
	r.t.Helper()
	r.fetched = nil
	return must(Sync(context.Background(), r.options(root)))(r.t)
}

// tree returns every file a reader uses, by relative path.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, "datasets"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// wantContent checks that the installed dataset is exactly these cards.
func wantContent(t *testing.T, root string, cards ...*card.Card) {
	t.Helper()
	s := snap(t, cards...)
	got := tree(t, root)
	if want := string(must(jsonl(s.Entries))(t)); got["datasets/go-linux/index.jsonl"] != want {
		t.Errorf("index.jsonl:\n%swant:\n%s", got["datasets/go-linux/index.jsonl"], want)
	}
	for name, data := range s.Files {
		if got["datasets/go-linux/"+name] != string(data) {
			t.Errorf("%s = %q, want %q", name, got["datasets/go-linux/"+name], data)
		}
	}
	for h, data := range s.Cards {
		if b, err := os.ReadFile(cardFile(root, h)); err != nil || !bytes.Equal(b, data) {
			t.Errorf("card %s: wrong bytes or %v", h, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(root, "tmp", "*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

type entry struct {
	tar.Header
	body string
}

func file(name, body string) entry {
	return entry{tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: int64(len(body))}, body}
}

// rawArchive writes any tar, valid or not.
func rawArchive(t *testing.T, trailer string, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := must(zstd.NewWriter(&out))(t)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		if err := tw.WriteHeader(&e.Header); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	io.WriteString(zw, trailer)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
