//go:build unix

// Package os_test checks the guidance for os.
package os_test

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, name, data string, perm fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), perm); err != nil {
		t.Fatal(err)
	}
}

func perm(t *testing.T, name string) fs.FileMode {
	t.Helper()
	i, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	return i.Mode().Perm()
}

func TestWriteFileKeepsPermissions(t *testing.T) {
	name := filepath.Join(t.TempDir(), "key")
	write(t, name, "old", 0o644)
	os.Chmod(name, 0o644) // whatever the umask is
	write(t, name, "secret", 0o600)
	if got := perm(t, name); got != 0o644 {
		t.Errorf("mode %o; the card says perm is ignored for an existing file", got)
	}
}

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "config")
	write(t, name, "old content", 0o644)
	os.Chmod(name, 0o644)

	// WriteFile truncates the file that readers have open.
	r, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	write(t, name, "new", 0o644)
	if i, _ := r.Stat(); i.Size() != 3 {
		t.Errorf("an open reader sees %d bytes", i.Size())
	}

	f, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		t.Fatal(err)
	}
	if got := perm(t, f.Name()); got != 0o600 {
		t.Errorf("CreateTemp mode %o", got)
	}
	f.WriteString("newer content")
	if err := f.Chmod(0o644); err != nil {
		t.Error(err)
	}
	f.Sync()
	f.Close()
	if err := os.Rename(f.Name(), name); err != nil {
		t.Error(err)
	}
	if i, _ := r.Stat(); i.Size() != 3 {
		t.Errorf("after the rename the open reader sees %d bytes", i.Size())
	}
	if got := perm(t, name); got != 0o644 {
		t.Errorf("mode %o", got)
	}
}

func TestRoot(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	os.Mkdir(dir, 0o755)
	secret := filepath.Join(base, "secret")
	write(t, secret, "secret", 0o600)
	write(t, filepath.Join(dir, "a"), "a", 0o600)
	for link, target := range map[string]string{"out": "../secret", "in": "a", "abs": filepath.Join(dir, "a")} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}

	if b, err := fs.ReadFile(os.DirFS(dir), "out"); string(b) != "secret" {
		t.Errorf("DirFS: %q, %v; the card says it follows the link", b, err)
	}
	if f, err := http.Dir(dir).Open("/out"); err != nil {
		t.Errorf("http.Dir: %v; the card says it follows the link", err)
	} else {
		f.Close()
	}
	if !filepath.IsLocal("out") {
		t.Error("IsLocal looks at links")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{"out", "../secret", secret, "abs"} {
		if b, err := root.ReadFile(name); err == nil {
			t.Errorf("Root read %s: %q", name, b)
		}
	}
	if err := root.WriteFile("../new", nil, 0o600); err == nil {
		t.Error("Root wrote outside")
	}
	if b, err := fs.ReadFile(root.FS(), "out"); err == nil {
		t.Errorf("Root.FS: %q", b)
	}
	if b, err := root.ReadFile("in"); string(b) != "a" {
		t.Errorf("in: %q, %v", b, err)
	}
	if err := root.MkdirAll("x/y", 0o755); err != nil {
		t.Error(err)
	}
	if err := root.WriteFile("x/y/z", []byte("z"), 0o600); err != nil {
		t.Error(err)
	}
}
