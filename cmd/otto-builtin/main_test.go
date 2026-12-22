package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunGo(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) string {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("api/go1.txt", "pkg fmt, func Print(...interface{})\n")
	write("src/fmt/doc.go", "// Package fmt formats text.\npackage fmt\n")
	seed := write("go.yaml", "lang: go\nmodules:\n  other:\n    - name: fmt\n      keywords: [text]\n")
	out := filepath.Join(root, "out")
	args := []string{"go", "-goroot", root, "-seed", seed, "-out", out}
	ctx := context.Background()

	var first []byte
	for i, want := range []string{"1 written, 0 unchanged", "0 written, 1 unchanged"} {
		var stdout bytes.Buffer
		if err := run(ctx, args, &stdout, io.Discard); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("run %d printed %q, want %q", i+1, stdout.String(), want)
		}
		b, err := os.ReadFile(filepath.Join(out, "stdlib/go/fmt.json"))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = b
		} else if !bytes.Equal(first, b) {
			t.Error("the second run changed the card")
		}
	}

	write("go.yaml", "lang: go\nmodules:\n  other:\n    - name: nosuch\n      keywords: [text]\n")
	if err := run(ctx, args, io.Discard, io.Discard); err == nil {
		t.Error("a seed entry the index lacks did not fail the run")
	}
	for _, args := range [][]string{nil, {"windows"}, {"go", "extra"}} {
		if err := run(ctx, args, io.Discard, io.Discard); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
