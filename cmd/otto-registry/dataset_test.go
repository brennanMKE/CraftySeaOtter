package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
)

func newKey(t *testing.T) (path, public string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "signing.key")
	code, out, stderr := exe(t, environment{}, "key", "new", path)
	if code != 0 {
		t.Fatal(stderr)
	}
	return path, strings.TrimSpace(out)
}

func TestKeyNew(t *testing.T) {
	path, public := newKey(t)
	info, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("%v, %v", info.Mode(), err)
	}
	key, err := readKey(path)
	if err != nil || encodeKey(key.Public().(ed25519.PublicKey)) != public {
		t.Errorf("printed %q, %v", public, err)
	}
	if code, _, _ := exe(t, environment{}, "key", "new", path); code == 0 {
		t.Error("replaced a key")
	}
	os.Chmod(path, 0o644)
	if _, err := readKey(path); err == nil && runtime.GOOS != "windows" {
		t.Error("used a key others can read")
	}

	// Inside a working tree, directly, deeper, or through a link.
	repo := t.TempDir()
	writeFiles(t, repo, map[string]string{".git": "gitdir: elsewhere", "sub/x": ""})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(repo, "sub"), link); err != nil {
		t.Skip(err)
	}
	for _, p := range []string{filepath.Join(repo, "k"), filepath.Join(repo, "sub", "k"), filepath.Join(repo, "new", "dir", "k"), filepath.Join(link, "k"), "k"} {
		if code, _, stderr := exe(t, environment{}, "key", "new", p); code != 1 || !strings.Contains(stderr, "working tree") {
			t.Errorf("%s: %d %s", p, code, stderr)
		}
		if _, err := os.Stat(p); err == nil {
			t.Errorf("wrote %s", p)
		}
	}
}

func TestDatasetBuild(t *testing.T) {
	key, public := newKey(t)
	pub, _ := base64.StdEncoding.DecodeString(public)
	trusted := []ed25519.PublicKey{pub}
	now := testNow
	env := environment{now: func() time.Time { return now }}
	ledger, out, client := t.TempDir(), t.TempDir(), t.TempDir()
	read := func(p string) string {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	zap, net := read("../../ingest/testdata/zap.card.json"), read("../../ingest/testdata/net.card.json")
	writeFiles(t, ledger, map[string]string{
		"cards/uber-go/zap.json":          zap,
		"builtin/stdlib/go/log/slog.json": read("../../ledger/builtin/stdlib/go/log/slog.json"),
		"vocab/keywords.yaml":             testVocab,
		"vocab/modules.yaml":              "schema: 1\n",
		"vocab/blueprints.yaml":           "schema: 1\n",
		"signals.jsonl":                   `{"package_id":"uber-go/zap","stars":1}` + "\n",
		"datasets/go-linux.yaml":          read("../../ledger/datasets/go-linux.yaml"),
	})
	build := func(want string, extra ...string) {
		t.Helper()
		code, stdout, stderr := exe(t, env, append([]string{"dataset", "build", "--ledger", ledger, "--out", out, "--key", key}, extra...)...)
		if code != 0 || !strings.Contains(stdout, want) {
			t.Fatalf("want %q: %d %s %s", want, code, stdout, stderr)
		}
	}
	var serial int64
	sync := func(cards int, changed bool) *dataset.Manifest {
		t.Helper()
		res, err := dataset.Sync(context.Background(), dataset.SyncOptions{
			Root: client, Dataset: "go-linux", From: dataset.Dir(filepath.Join(out, "public")), Trusted: trusted, Serial: serial, Now: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Manifest.CardCount != cards || res.Changed != changed || res.Manifest.Serial <= serial {
			t.Fatalf("%+v changed %v, after serial %d", res.Manifest, res.Changed, serial)
		}
		serial = res.Manifest.Serial
		return res.Manifest
	}

	build("new base, serial 1, 2 cards, base 2026-12 ")
	sync(2, true)
	build("unchanged, serial 2")
	sync(2, false)
	writeFiles(t, ledger, map[string]string{"cards/golang/net.json": net})
	build("delta, serial 3, 3 cards")
	sync(3, true)
	build("unchanged, serial 4") // the same delta, signed again
	if m := sync(3, false); m.Delta == nil || m.Delta.Seq != 1 {
		t.Errorf("%+v", m.Delta)
	}
	os.Remove(filepath.Join(ledger, "cards/uber-go/zap.json"))
	build("delta, serial 5, 2 cards")
	if m := sync(2, true); m.Delta.Seq != 2 {
		t.Errorf("%+v", m.Delta)
	}

	// Compaction flattens what is published. A card new in the ledger waits.
	writeFiles(t, ledger, map[string]string{"cards/uber-go/zap.json": zap})
	build("compacted base, serial 6, 2 cards, base 2026-12.2 ", "--compact")
	if m := sync(2, true); m.Delta != nil {
		t.Errorf("%+v", m.Delta)
	}
	now = now.AddDate(0, 1, 0)
	build("delta, serial 7, 3 cards, base 2026-12.2 ")
	if m := sync(3, true); m.Delta.Seq != 1 {
		t.Errorf("%+v", m.Delta)
	}
	build("compacted base, serial 8, 3 cards, base 2027-01 ", "--compact")
	sync(3, true)

	// A new key needs the old one named once.
	oldPublic := public
	key, public = newKey(t)
	if code, _, _ := exe(t, env, "dataset", "build", "--ledger", ledger, "--out", out, "--key", key); code == 0 {
		t.Error("an unknown key replaced a manifest")
	}
	build("unchanged", "--old-public-key", oldPublic)
	pub, _ = base64.StdEncoding.DecodeString(public)
	trusted = []ed25519.PublicKey{pub}
	sync(3, true) // a client that no longer trusts the old key installs again
	if got := read(filepath.Join(out, "public/keys/registry-signing.pub")); got != public+"\n" {
		t.Errorf("public key %q", got)
	}

	// Without the state the serial would start again.
	os.Remove(filepath.Join(out, "state.json"))
	if code, _, stderr := exe(t, env, "dataset", "build", "--ledger", ledger, "--out", out, "--key", key); code == 0 || !strings.Contains(stderr, "restore it") {
		t.Errorf("built without state: %s", stderr)
	}
	if _, err := os.Stat(filepath.Join(out, "build.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Error("left the lock behind")
	}
	if code, _, _ := exe(t, env, "dataset", "build", "--ledger", ledger, "--out", "built", "--key", key); code == 0 {
		t.Error("built inside the repo")
	}
}

// Compaction signs what the published archives hold, so it must be what was built.
func TestCompactRefusesChangedArchives(t *testing.T) {
	key, _ := newKey(t)
	env := environment{now: func() time.Time { return testNow }}
	read := func(p string) string {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	zap := read("../../ingest/testdata/zap.card.json")
	build := func(card string) (out string, run func(extra ...string) (int, string)) {
		ledger, out := t.TempDir(), t.TempDir()
		writeFiles(t, ledger, map[string]string{
			"cards/uber-go/zap.json": card, "signals.jsonl": "", "datasets/go-linux.yaml": read("../../ledger/datasets/go-linux.yaml"),
			"vocab/keywords.yaml": testVocab, "vocab/modules.yaml": "schema: 1\n", "vocab/blueprints.yaml": "schema: 1\n",
		})
		run = func(extra ...string) (int, string) {
			code, _, stderr := exe(t, env, append([]string{"dataset", "build", "--ledger", ledger, "--out", out, "--key", key}, extra...)...)
			return code, stderr
		}
		if code, stderr := run(); code != 0 {
			t.Fatal(stderr)
		}
		return out, run
	}
	out, run := build(zap)
	other, _ := build(strings.Replace(zap, `"name":"zap"`, `"name":"forged"`, 1))
	const base = "public/datasets/go-linux/base/2026-12.tar.zst"
	good := read(filepath.Join(out, base))
	writeFiles(t, out, map[string]string{base: read(filepath.Join(other, base))})
	manifest := read(filepath.Join(out, "public/datasets/go-linux/manifest.json"))
	if code, stderr := run("--compact"); code != 1 || !strings.Contains(stderr, "is not the one that was built") {
		t.Errorf("%d %s", code, stderr)
	}
	if read(filepath.Join(out, "public/datasets/go-linux/manifest.json")) != manifest {
		t.Error("signed a new manifest")
	}
	writeFiles(t, out, map[string]string{base: good})
	if code, stderr := run("--compact"); code != 0 {
		t.Errorf("after restoring it: %s", stderr)
	}
}
