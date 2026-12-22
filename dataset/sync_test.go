package dataset

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store"
	storefs "github.com/Kolonnade/Poikile/store/fs"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

func TestSyncDownloadsOnlyWhatChanged(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", pkg("a", "1"), pkg("b", "1"))
	res := r.sync(root)
	wantContent(t, root, pkg("a", "1"), pkg("b", "1"))
	if !res.Changed || len(r.fetched) != 2 {
		t.Errorf("first sync: %+v, fetched %v", res, r.fetched)
	}

	res = r.sync(root)
	if res.Changed || res.Downloaded != 0 || len(r.fetched) != 1 {
		t.Errorf("nothing new: %+v, fetched %v", res, r.fetched)
	}

	r.publishDelta(pkg("a", "2"), pkg("b", "1"))
	res = r.sync(root)
	wantContent(t, root, pkg("a", "2"), pkg("b", "1"))
	if want := []string{ManifestPath("go-linux"), DeltaPath("go-linux", "2026-12", 1)}; !res.Changed || !reflect.DeepEqual(r.fetched, want) {
		t.Errorf("delta: %+v, fetched %v", res, r.fetched)
	}

	// Signed again with nothing changed: only the manifest moves.
	raw, _, _ := r.p.Get(context.Background(), testBucket, ManifestPath("go-linux"))
	m := must(Open(must(io.ReadAll(raw))(t), pubs(r.key)))(t)
	r.now = r.now.Add(24 * time.Hour)
	r.serial++
	r.publish(NewManifest("go-linux", r.serial, r.now, m.CardCount, m.Base, m.Delta), nil, nil, nil)
	res = r.sync(root)
	if res.Changed || res.Downloaded != 0 {
		t.Errorf("signed again: %+v", res)
	}
	if st := must(Status(root, "go-linux", r.now))(t); st.Manifest.Serial != r.serial || st.Stale {
		t.Errorf("status %+v", st)
	}
	wantContent(t, root, pkg("a", "2"), pkg("b", "1"))

	// A new base resets the delta.
	r.publishBase("2027-01", pkg("a", "2"), pkg("c", "1"))
	r.sync(root)
	wantContent(t, root, pkg("a", "2"), pkg("c", "1"))
}

func TestSyncManyDeltasBehind(t *testing.T) {
	r, root, fresh := newRegistry(t), t.TempDir(), t.TempDir()
	r.publishBase("2026-12", pkg("a", "0"), pkg("b", "0"))
	r.sync(root)
	for i := 1; i <= 9; i++ {
		r.publishDelta(pkg("a", fmt.Sprint(i)), pkg(fmt.Sprintf("only%d", i), "x"))
	}
	r.sync(root)
	if len(r.fetched) != 2 || r.fetched[1] != DeltaPath("go-linux", "2026-12", 9) {
		t.Errorf("fetched %v", r.fetched)
	}
	wantContent(t, root, pkg("a", "9"), pkg("only9", "x"))
	r.sync(fresh)
	if !reflect.DeepEqual(tree(t, root), tree(t, fresh)) {
		t.Error("a client that was behind differs from a new one")
	}
}

func TestTombstoneThenAddedAgain(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", pkg("a", "1"), pkg("b", "1"))
	r.sync(root)
	r.publishDelta(pkg("a", "1"))
	r.sync(root)
	wantContent(t, root, pkg("a", "1"))
	// The same card as in the base: the delta doesn't mention it at all.
	r.publishDelta(pkg("a", "1"), pkg("b", "1"))
	r.sync(root)
	wantContent(t, root, pkg("a", "1"), pkg("b", "1"))
	r.publishDelta(pkg("a", "1"))
	r.sync(root)
	r.publishDelta(pkg("a", "1"), pkg("b", "2"))
	r.sync(root)
	wantContent(t, root, pkg("a", "1"), pkg("b", "2"))
}

// Every rejected sync must leave the installed data exactly as it was.
func TestSyncRejects(t *testing.T) {
	flip := func(suffix string) func(string, []byte) []byte {
		return func(p string, b []byte) []byte {
			if strings.HasSuffix(p, suffix) {
				b = bytes.Clone(b)
				b[len(b)/2] ^= 1
			}
			return b
		}
	}
	other := newKey(t)
	for name, tc := range map[string]struct {
		change func(*registry, *SyncOptions)
		want   error
	}{
		"tampered manifest": {func(r *registry, _ *SyncOptions) { r.mangle = flip("manifest.json") }, ErrSignature},
		"tampered signature": {func(r *registry, _ *SyncOptions) {
			r.mangle = func(p string, b []byte) []byte {
				if strings.HasSuffix(p, "manifest.json") {
					b = bytes.Clone(b)
					b[len(b)-20] ^= 1
				}
				return b
			}
		}, ErrSignature},
		"wrong key":      {func(_ *registry, o *SyncOptions) { o.Trusted = pubs(other) }, ErrSignature},
		"tampered delta": {func(r *registry, _ *SyncOptions) { r.mangle = flip("-2.tar.zst") }, ErrCorrupt},
		"truncated delta": {func(r *registry, _ *SyncOptions) {
			r.mangle = func(p string, b []byte) []byte {
				if strings.HasSuffix(p, "-2.tar.zst") {
					return b[:len(b)-1]
				}
				return b
			}
		}, ErrCorrupt},
		"endless delta": {func(r *registry, _ *SyncOptions) {
			r.mangle = func(p string, b []byte) []byte {
				if strings.HasSuffix(p, "-2.tar.zst") {
					return append(bytes.Clone(b), make([]byte, 1<<20)...)
				}
				return b
			}
		}, ErrCorrupt},
		"older than the caller accepted": {func(_ *registry, o *SyncOptions) { o.Serial = 99 }, ErrRollback},
		"expired":                        {func(_ *registry, o *SyncOptions) { o.Now = t0.Add(Lifetime) }, ErrExpired},
		"wrong card count": {func(r *registry, _ *SyncOptions) {
			r.serial++
			r.publish(NewManifest("go-linux", r.serial, r.now, 77, r.baseRef, nil), nil, nil, nil)
		}, ErrCorrupt},
	} {
		t.Run(name, func(t *testing.T) {
			r, root := newRegistry(t), t.TempDir()
			r.publishBase("2026-12", pkg("a", "1"))
			r.publishDelta(pkg("a", "2"))
			r.sync(root)
			before := tree(t, root)
			r.publishDelta(pkg("a", "3"))
			o := r.options(root)
			tc.change(r, &o)
			if _, err := Sync(context.Background(), o); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(tree(t, root), before) {
				t.Error("the installed data changed")
			}
			wantContent(t, root, pkg("a", "2"))
		})
	}
}

func TestSyncRollback(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", pkg("a", "1"))
	body, _, _ := r.p.Get(context.Background(), testBucket, ManifestPath("go-linux"))
	old := must(io.ReadAll(body))(t)
	r.publishDelta(pkg("a", "2"))
	r.sync(root)
	r.mangle = func(p string, b []byte) []byte {
		if p == ManifestPath("go-linux") {
			return old
		}
		return b
	}
	// The installed manifest is enough; the caller stored no serial.
	if _, err := Sync(context.Background(), r.options(root)); !errors.Is(err, ErrRollback) {
		t.Errorf("older manifest: %v", err)
	}
	forged := must(Sign(NewManifest("go-linux", r.serial, r.now, 1, r.baseRef, nil), r.key))(t)
	old = forged
	if _, err := Sync(context.Background(), r.options(root)); !errors.Is(err, ErrRollback) {
		t.Errorf("same serial, other content: %v", err)
	}
	wantContent(t, root, pkg("a", "2"))
}

func TestSyncWrongDataset(t *testing.T) {
	r := newRegistry(t)
	r.publishBase("2026-12", pkg("a", "1"))
	o := r.options(t.TempDir())
	o.Dataset = "swift-macos"
	o.From = fetchFunc(func(ctx context.Context, p string) (io.ReadCloser, error) {
		return r.Fetch(ctx, strings.Replace(p, "swift-macos", "go-linux", 1))
	})
	if _, err := Sync(context.Background(), o); !errors.Is(err, ErrWrongDataset) {
		t.Error(err)
	}
	o.Dataset = "../x"
	if _, err := Sync(context.Background(), o); err == nil {
		t.Error("accepted a dataset id with a path")
	}
}

type fetchFunc func(context.Context, string) (io.ReadCloser, error)

func (f fetchFunc) Fetch(ctx context.Context, p string) (io.ReadCloser, error) { return f(ctx, p) }

func TestStaleDataStaysUsable(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	if _, err := Status(root, "go-linux", t0); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("not installed: %v", err)
	}
	r.publishBase("2026-12", pkg("a", "1"))
	r.sync(root)
	if st := must(Status(root, "go-linux", t0.Add(Lifetime-time.Second)))(t); st.Stale {
		t.Error("stale before it expires")
	}
	r.now = t0.Add(Lifetime)
	if _, err := Sync(context.Background(), r.options(root)); !errors.Is(err, ErrExpired) {
		t.Errorf("sync: %v", err)
	}
	if st := must(Status(root, "go-linux", r.now))(t); !st.Stale || st.Manifest.CardCount != 1 {
		t.Errorf("status %+v", st)
	}
	wantContent(t, root, pkg("a", "1"))
}

func TestInterruptedSync(t *testing.T) {
	stop := errors.New("stopped")
	for _, at := range []string{"delta", "cards", "swap"} {
		t.Run(at, func(t *testing.T) {
			r, root := newRegistry(t), t.TempDir()
			r.publishBase("2026-12", pkg("a", "1"), pkg("b", "1"))
			r.sync(root)
			r.publishDelta(pkg("a", "2"), pkg("c", "1"))
			o := r.options(root)
			o.step = func(s string) error {
				if s == at {
					return stop
				}
				return nil
			}
			if _, err := Sync(context.Background(), o); !errors.Is(err, stop) {
				t.Fatal(err)
			}
			wantContent(t, root, pkg("a", "1"), pkg("b", "1"))
			r.sync(root)
			wantContent(t, root, pkg("a", "2"), pkg("c", "1"))
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		r, root := newRegistry(t), t.TempDir()
		r.publishBase("2026-12", pkg("a", "1"))
		r.sync(root)
		r.publishDelta(pkg("a", "2"))
		ctx, cancel := context.WithCancel(context.Background())
		o := r.options(root)
		o.From = fetchFunc(func(_ context.Context, p string) (io.ReadCloser, error) {
			if strings.Contains(p, "/delta/") {
				defer cancel()
			}
			return r.Fetch(context.Background(), p)
		})
		if _, err := Sync(ctx, o); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		wantContent(t, root, pkg("a", "1"))
	})
}

// Killed between the two renames, on a system without an atomic exchange.
func TestRecoverSwap(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", pkg("a", "1"))
	r.sync(root)
	dir, old := filepath.Join(root, "datasets", "go-linux"), oldDir(root, "go-linux")
	if err := os.Rename(dir, old); err != nil {
		t.Fatal(err)
	}
	must(Status(root, "go-linux", t0))(t)
	wantContent(t, root, pkg("a", "1"))

	next := filepath.Join(root, "tmp", "next")
	if err := errors.Join(os.Mkdir(next, 0o755), os.WriteFile(filepath.Join(next, "x"), nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if err := swapByRename(root, "go-linux", next); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); err != nil {
		t.Error(err)
	}
	if err := swapByRename(root, "go-linux", filepath.Join(root, "missing")); err == nil {
		t.Error("no error")
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); err != nil {
		t.Errorf("a failed swap was not undone: %v", err)
	}
}

// A reader must find a complete dataset at every moment of a sync.
func TestReadersDuringSync(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("no atomic exchange")
	}
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", pkg("a", "0"))
	r.sync(root)
	stop, done := make(chan bool), make(chan error, 1)
	go func() {
		for {
			select {
			case <-stop:
				done <- nil
				return
			default:
			}
			if _, err := os.ReadFile(filepath.Join(root, "datasets/go-linux/index.jsonl")); err != nil {
				done <- err
				return
			}
		}
	}()
	for i := range 30 {
		r.publishDelta(pkg("a", fmt.Sprint(i+1)))
		r.sync(root)
	}
	close(stop)
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestSyncRepairsDamage(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", pkg("a", "1"), pkg("b", "1"))
	r.sync(root)
	for h := range snap(t, pkg("a", "1")).Cards {
		os.WriteFile(cardFile(root, h), []byte("{}"), 0o644)
	}
	res := r.sync(root)
	if !res.Changed || res.Downloaded != 0 {
		t.Errorf("%+v", res)
	}
	wantContent(t, root, pkg("a", "1"), pkg("b", "1"))

	os.WriteFile(filepath.Join(root, "datasets/go-linux", baseFile), []byte("x"), 0o644)
	r.publishDelta(pkg("a", "2"))
	r.sync(root)
	if len(r.fetched) != 3 {
		t.Errorf("fetched %v", r.fetched)
	}
	wantContent(t, root, pkg("a", "2"))
}

// A key that is no longer trusted must not leave a serial that blocks its
// successor.
func TestKeyRotation(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	r.serial = 1 << 40
	r.publishBase("2026-12", pkg("a", "1"))
	r.sync(root)
	n := newRegistry(t)
	n.publishBase("2026-12", pkg("a", "2"))
	n.sync(root)
	wantContent(t, root, pkg("a", "2"))
}

func TestPrune(t *testing.T) {
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", pkg("a", "1"), pkg("b", "1"))
	r.sync(root)
	r.publishDelta(pkg("a", "2"), pkg("b", "1"))
	r.sync(root)
	if n := must(Prune(root, time.Now().Add(-time.Hour)))(t); n != 0 {
		t.Errorf("pruned %d recent cards", n)
	}
	if n := must(Prune(root, time.Now().Add(time.Hour)))(t); n != 1 {
		t.Errorf("pruned %d cards, want 1", n)
	}
	wantContent(t, root, pkg("a", "2"), pkg("b", "1"))
}

func TestFetchers(t *testing.T) {
	src := t.TempDir()
	key := newKey(t)
	s := snap(t, pkg("a", "1"))
	b := must(s.Base())(t)
	raw := must(Sign(NewManifest("go-linux", 1, t0, 1, NewBaseRef("go-linux", "2026-12", b), nil), key))(t)
	for p, data := range map[string][]byte{ManifestPath("go-linux"): raw, BasePath("go-linux", "2026-12"): b} {
		p = filepath.Join(src, p)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, data, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.StripPrefix("/r", http.FileServer(http.Dir(src))))
	defer srv.Close()
	for _, f := range []Fetcher{Dir(src), HTTP{Base: srv.URL + "/r"}, HTTP{Base: srv.URL + "/r/", Client: srv.Client()}} {
		root := t.TempDir()
		must(Sync(context.Background(), SyncOptions{Root: root, Dataset: "go-linux", From: f, Trusted: pubs(key), Now: t0}))(t)
		wantContent(t, root, pkg("a", "1"))
		if _, err := f.Fetch(context.Background(), "missing"); err == nil {
			t.Errorf("%T: no error for a missing file", f)
		}
	}
	if _, err := Dir(filepath.Join(src, "datasets")).Fetch(context.Background(), "../datasets/go-linux/manifest.json"); err == nil {
		t.Error("Dir read outside its root")
	}
}

func TestPublish(t *testing.T) {
	ctx := context.Background()
	disk := must(storefs.New(t.TempDir(), storefs.Options{Secret: bytes.Repeat([]byte("x"), 16)}))(t)
	if err := disk.EnsureBucket(ctx, testBucket, bucket.Baseline("https://example.com")); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]store.Provider{"memory": newRegistry(t).p, "fs": disk} {
		t.Run(name, func(t *testing.T) {
			key := newKey(t)
			s := snap(t, pkg("a", "1"))
			b := must(s.Base())(t)
			ref := NewBaseRef("go-linux", "2026-12", b)
			sign := func(serial int64, ref BaseRef, d *DeltaRef) []byte {
				return must(Sign(NewManifest("go-linux", serial, t0, 1, ref, d), key))(t)
			}
			put := func(r Release) error { return Publish(ctx, p, testBucket, pubs(key), r) }
			info := func(k string) (store.ObjectInfo, error) {
				body, i, err := p.Get(ctx, testBucket, k)
				if err == nil {
					body.Close()
				}
				return i, err
			}

			// A manifest must not appear before the files it names.
			if err := put(Release{Manifest: sign(1, ref, nil)}); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("missing base: %v", err)
			}
			if _, err := info(ManifestPath("go-linux")); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("manifest was written: %v", err)
			}

			rel := Release{Manifest: sign(2, ref, nil), Base: b, Cards: s.Cards}
			for range 2 { // publishing the same release again is fine
				if err := put(rel); err != nil {
					t.Fatal(err)
				}
			}
			if i, err := info(ref.Path); err != nil || i.ContentType != "application/zstd" || !strings.Contains(i.CacheControl, "immutable") {
				t.Errorf("base: %+v %v", i, err)
			}
			if i, err := info(ManifestPath("go-linux")); err != nil || i.CacheControl != "public, max-age=300" {
				t.Errorf("manifest: %+v %v", i, err)
			}
			if _, err := info(CardPath(s.Entries[0].CardHash)); err != nil {
				t.Error(err)
			}

			b2 := must(snap(t, pkg("a", "2")).Base())(t)
			ref2 := NewBaseRef("go-linux", "2026-12", b2) // same id, other bytes
			if err := put(Release{Manifest: sign(3, ref2, nil), Base: b2}); !errors.Is(err, ErrConflict) {
				t.Errorf("overwriting a base: %v", err)
			}
			if err := put(Release{Manifest: sign(3, ref2, nil)}); !errors.Is(err, ErrConflict) {
				t.Errorf("naming other bytes: %v", err)
			}
			if err := put(Release{Manifest: sign(3, ref, nil), Base: b2}); !errors.Is(err, ErrCorrupt) {
				t.Errorf("base not in manifest: %v", err)
			}
			if err := put(Release{Manifest: sign(1, ref, nil)}); !errors.Is(err, ErrRollback) {
				t.Errorf("older serial: %v", err)
			}
			if err := put(Release{Manifest: sign(3, ref, nil), Cards: map[string][]byte{"x": nil}}); !errors.Is(err, ErrCorrupt) {
				t.Errorf("bad card: %v", err)
			}
			if err := Publish(ctx, p, testBucket, pubs(newKey(t)), rel); !errors.Is(err, ErrSignature) {
				t.Errorf("wrong key: %v", err)
			}
		})
	}
}

func TestLargeDataset(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	var cards []*card.Card
	for i := range 1000 {
		cards = append(cards, pkg(fmt.Sprintf("p%d", i), "x"))
	}
	r, root := newRegistry(t), t.TempDir()
	r.publishBase("2026-12", cards...)
	start := time.Now()
	res := r.sync(root)
	t.Logf("1000 cards: %d bytes, %v", res.Downloaded, time.Since(start))
	wantContent(t, root, cards...)
}
