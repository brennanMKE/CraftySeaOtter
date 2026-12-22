package dataset

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

func TestParseID(t *testing.T) {
	for id, want := range map[string][2]string{
		"go-linux": {"", "go-linux"}, "acme/platform": {"acme", "platform"}, "a1-b/c-2": {"a1-b", "c-2"}, "platform": {"", "platform"},
	} {
		if company, name, err := ParseID(id); err != nil || company != want[0] || name != want[1] {
			t.Errorf("%s: %q, %q, %v", id, company, name, err)
		}
	}
	long := strings.Repeat("a", 65)
	for _, id := range []string{
		"", "/", "a/", "/a", "a//b", "a/b/c", "..", "../a", "a/..", "./a", "a/.", "A/b", "a/B", "a b", "a/b ", "a+b", "a/b+c", `a\b`, "a:b",
		"a%2fb", "a/b\n", "-a/b", "a/-b", "a.b/c", "é/a", "platform/x", "stdlib/x", long, long + "/a", "a/" + long,
	} {
		if _, _, err := ParseID(id); err == nil {
			t.Errorf("accepted %q", id)
		}
	}
}

// A company's dataset goes through the build, the manifest, the publisher and the
// sync, next to a public dataset that has the company's name.
func TestCompanyDataset(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	client := pkg("client", "x")
	client.PackageID, client.Repo, client.Install = "acme:git.example.com/client", "https://git.example.com/client", nil
	client.Release.NotesURL = ""
	d := goLinux()
	d.Visibility = Private
	publish := func(id string, cards ...*card.Card) {
		t.Helper()
		def := *d
		if def.ID = id; !strings.Contains(id, "/") {
			def.Visibility = Public
		}
		s := must(def.Select(cards, nil))(t)
		b := must(s.Base())(t)
		r.serial++
		r.publish(NewManifest(id, r.serial, r.now, len(cards), NewBaseRef(id, fmt.Sprintf("2026-12.%d", r.serial), b), nil), b, nil, nil)
	}
	sync := func(id string) {
		t.Helper()
		o := r.options(root)
		o.Dataset = id
		if res := must(Sync(context.Background(), o))(t); !res.Changed {
			t.Errorf("%s did not change", id)
		}
	}
	installed := func(want ...string) {
		t.Helper()
		if got := must(Installed(root))(t); !slices.Equal(got, want) {
			t.Errorf("installed %v, want %v", got, want)
		}
	}
	installed()
	publish("acme/platform", client)
	publish("acme/base", client)
	publish("acme", pkg("a", "1"))
	for _, id := range []string{"acme", "acme/platform", "acme/base"} {
		sync(id)
	}
	installed("acme", "acme/base", "acme/platform")
	if st := must(Status(root, "acme/platform", t0))(t); st.Manifest.Base.Path != "datasets/acme/platform/base/2026-12.1.tar.zst" {
		t.Errorf("base path %s", st.Manifest.Base.Path)
	}

	// Replacing or losing the public dataset leaves the company's alone, also
	// where the swap takes two renames.
	next := filepath.Join(root, "tmp", "next")
	if err := os.CopyFS(next, os.DirFS(Path(root, "acme/platform"))); err != nil {
		t.Fatal(err)
	}
	if err := swapByRename(root, "acme/platform", next); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(Path(root, "acme/platform"), oldDir(root, "acme/platform")); err != nil { // died between the renames
		t.Fatal(err)
	}
	publish("acme", pkg("a", "2"))
	sync("acme")
	if _, err := Status(root, "acme/platform", t0); err != nil { // brings it back
		t.Error(err)
	}
	installed("acme", "acme/base", "acme/platform")
	if err := os.RemoveAll(Path(root, "acme")); err != nil {
		t.Fatal(err)
	}
	installed("acme/base", "acme/platform")
	if n := must(Prune(root, time.Now().Add(time.Hour)))(t); n == 0 {
		t.Error("the public dataset's cards were not pruned")
	}
	if _, err := os.Stat(cardFile(root, must(client.Hash())(t))); err != nil {
		t.Error("prune took a card that a company's dataset uses")
	}

	o := r.options(root)
	o.Dataset = "acme/other"
	o.From = fetchFunc(func(ctx context.Context, p string) (io.ReadCloser, error) {
		return r.Fetch(ctx, strings.Replace(p, "acme/other", "acme/platform", 1))
	})
	if _, err := Sync(context.Background(), o); !errors.Is(err, ErrWrongDataset) {
		t.Errorf("another dataset's manifest: %v", err)
	}
	if _, err := Status(root, "acme/../../x", t0); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Status took a path: %v", err)
	}
}
