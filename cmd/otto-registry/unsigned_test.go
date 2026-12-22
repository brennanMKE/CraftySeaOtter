package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
)

func TestUnsignedDatasetBuild(t *testing.T) {
	key, public := newKey(t)
	env := environment{now: func() time.Time { return testNow }}
	ledger, out := t.TempDir(), t.TempDir()
	zap, err := os.ReadFile("../../ingest/testdata/zap.card.json")
	if err != nil {
		t.Fatal(err)
	}
	private := strings.NewReplacer("https://github.com/uber-go/zap", "https://git.acme.example/uber-go/zap", `"uber-go/zap"`, `"acme:git.acme.example/uber-go/zap"`).Replace(string(zap))
	const def = "id: ID\ntitle: x\nquery: \"lang:go\"\nbase_schedule: { week_of_month: 1, weekday: tue }\nvisibility: VIS\n"
	definition := func(id, visibility string) string {
		return strings.NewReplacer("ID", id, "VIS", visibility).Replace(def)
	}
	writeFiles(t, ledger, map[string]string{"cards/acme/zap.json": private, "datasets/acme/platform.yaml": definition("acme/platform", "private")})
	build := func(want int, text string, extra ...string) {
		t.Helper()
		code, stdout, stderr := exe(t, env, append([]string{"dataset", "build", "--ledger", ledger, "--out", out}, extra...)...)
		if code != want || !strings.Contains(stdout+stderr, text) {
			t.Errorf("%v: exit %d, want %d with %q\n%s%s", extra, code, want, text, stdout, stderr)
		}
	}
	build(2, "either --key or --unsigned")
	build(2, "either --key or --unsigned", "--unsigned", "--key", key)
	build(0, "acme/platform: new base, serial 1, 1 cards", "--unsigned")
	build(0, "unchanged, serial 2", "--unsigned")
	client := t.TempDir()
	res, err := dataset.Sync(context.Background(), dataset.SyncOptions{Root: client, Dataset: "acme/platform", From: dataset.Dir(filepath.Join(out, "public")), Unsigned: true, Now: testNow})
	if err != nil || res.Manifest.CardCount != 1 {
		t.Errorf("%+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(out, "public/keys")); err == nil {
		t.Error("published a key for unsigned datasets")
	}

	// To sign, and to stop signing, are both choices.
	writeFiles(t, ledger, map[string]string{"signals.jsonl": "", "vocab/keywords.yaml": "", "vocab/modules.yaml": "", "vocab/blueprints.yaml": ""})
	build(1, "manifest being replaced", "--key", key)
	build(0, "serial 4", "--key", key, "--old-public-key", "unsigned")
	build(1, "manifest being replaced", "--unsigned")
	build(0, "serial 6", "--unsigned", "--old-public-key", public)

	// One public dataset stops the build before anything is written.
	writeFiles(t, ledger, map[string]string{"datasets/go-linux.yaml": definition("go-linux", "public")})
	build(2, "go-linux is public, and a public dataset must be signed", "--unsigned")
	build(0, "serial 7", "--unsigned", "--only", "acme/platform")
}
