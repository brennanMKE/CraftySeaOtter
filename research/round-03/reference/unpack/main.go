// Command unpack extracts an archive received from outside into a folder, all or nothing.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type kind int

const (
	file kind = iota
	folder
	symlink
	hardlink
)

type entry struct {
	name   string
	kind   kind
	mode   fs.FileMode
	mtime  time.Time
	target string
	body   io.Reader
}

type extractor struct {
	root  *os.Root // staging folder
	left  int64
	paths []string
	dirs  []string // every folder, in creation order
	seen  map[string]kind
	links []entry
}

func clean(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	if path.IsAbs(name) {
		return "", fmt.Errorf("%q is an absolute path", name)
	}
	p := path.Clean(name)
	if !filepath.IsLocal(p) {
		return "", fmt.Errorf("%q leads outside the destination", name)
	}
	return p, nil
}

func (x *extractor) mkdir(p string) error {
	if p == "." {
		return nil
	}
	if k, ok := x.seen[p]; ok {
		if k != folder {
			return fmt.Errorf("%q is both a file and a folder", p)
		}
		return nil
	}
	if err := x.mkdir(path.Dir(p)); err != nil {
		return err
	}
	if err := x.root.Mkdir(p, 0o755); err != nil {
		return err
	}
	x.seen[p] = folder
	x.dirs = append(x.dirs, p)
	return nil
}

func (x *extractor) add(e entry) error {
	p, err := clean(e.name)
	if err != nil {
		return err
	}
	if e.kind == folder {
		return x.mkdir(p)
	}
	if p == "." {
		return fmt.Errorf("bad entry name %q", e.name)
	}
	if err := x.mkdir(path.Dir(p)); err != nil {
		return err
	}
	if _, dup := x.seen[p]; dup {
		return fmt.Errorf("%q is in the archive twice", p)
	}
	x.seen[p] = e.kind
	x.paths = append(x.paths, p)
	switch e.kind {
	case symlink:
		// Links are made last, so no entry can be written through one.
		if path.IsAbs(e.target) || !filepath.IsLocal(path.Join(path.Dir(p), e.target)) {
			return fmt.Errorf("link %q leads outside the destination", p)
		}
		e.name = p
		x.links = append(x.links, e)
		return nil
	case hardlink:
		t, err := clean(e.target)
		if err != nil {
			return err
		}
		if k, ok := x.seen[t]; !ok || (k != file && k != hardlink) {
			return fmt.Errorf("link %q to unknown file %q", p, t)
		}
		return x.root.Link(t, p)
	}
	perm := 0o644 | e.mode.Perm()&0o111
	out, err := x.root.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(e.body, x.left+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	if x.left -= n; x.left < 0 {
		return errors.New("the unpacked files are larger than the allowed size")
	}
	if e.mtime.IsZero() {
		return nil
	}
	return x.root.Chtimes(p, e.mtime, e.mtime)
}

func (x *extractor) zip(name string) error {
	r, err := zip.OpenReader(name)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		e := entry{name: f.Name, mode: f.Mode(), mtime: f.Modified}
		switch {
		case strings.HasSuffix(f.Name, "/") || f.Mode().IsDir():
			e.kind = folder
			if err := x.add(e); err != nil {
				return err
			}
			continue
		case f.Mode()&fs.ModeSymlink != 0:
			e.kind = symlink
		case !f.Mode().IsRegular():
			return fmt.Errorf("%q is not a file, folder or link", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		e.body = rc
		if e.kind == symlink {
			b, err := io.ReadAll(io.LimitReader(rc, 4097))
			if err != nil {
				return err
			}
			e.target = string(b)
		}
		err = x.add(e)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (x *extractor) tar(name string, zipped bool) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	var in io.Reader = f
	if zipped {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		in = gz
	}
	tr := tar.NewReader(in)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		e := entry{name: h.Name, mode: h.FileInfo().Mode(), mtime: h.ModTime, target: h.Linkname, body: tr}
		switch h.Typeflag {
		case tar.TypeReg:
		case tar.TypeDir:
			e.kind = folder
		case tar.TypeSymlink:
			e.kind = symlink
		case tar.TypeLink:
			e.kind = hardlink
		case tar.TypeXGlobalHeader:
			continue
		default:
			return fmt.Errorf("%q is not a file, folder or link", h.Name)
		}
		if err := x.add(e); err != nil {
			return err
		}
	}
	// Read to the end so that the gzip checksum is verified; padding only.
	_, err = io.Copy(io.Discard, io.LimitReader(in, 1<<30))
	return err
}

func (x *extractor) run(archive string) error {
	lower := strings.ToLower(archive)
	var err error
	switch {
	case strings.HasSuffix(lower, ".zip"):
		err = x.zip(archive)
	case strings.HasSuffix(lower, ".tar"):
		err = x.tar(archive, false)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		err = x.tar(archive, true)
	default:
		err = errors.New("not a .zip, .tar, .tar.gz or .tgz file")
	}
	if err != nil {
		return err
	}
	for _, l := range x.links {
		if err := x.root.Symlink(l.target, l.name); err != nil {
			return err
		}
	}
	// A chain of links can lead outside even if each one looks local.
	for _, l := range x.links {
		if _, err := x.root.Stat(l.name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("link %q: %w", l.name, err)
		}
	}
	return nil
}

// install moves the staged tree into dest and undoes everything if a step fails.
func (x *extractor) install(stage, dest string) (err error) {
	var undo []string
	defer func() {
		if err != nil {
			for i := len(undo) - 1; i >= 0; i-- {
				os.Remove(undo[i])
			}
		}
	}()
	droot, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer droot.Close()
	for _, d := range x.dirs {
		if fi, err := droot.Lstat(d); err == nil {
			if !fi.IsDir() {
				return fmt.Errorf("%s is already there and is not a folder", d)
			}
			continue
		}
		if err := droot.Mkdir(d, 0o755); err != nil {
			return err
		}
		undo = append(undo, filepath.Join(dest, d))
	}
	for _, p := range x.paths {
		if _, err := droot.Lstat(p); err == nil {
			return fmt.Errorf("%s is already there", p)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, p := range x.paths {
		to := filepath.Join(dest, p)
		if err := os.Rename(filepath.Join(stage, p), to); err != nil {
			return err
		}
		undo = append(undo, to)
	}
	return nil
}

func unpack(archive, dest string, max int64) (paths []string, err error) {
	dest, err = filepath.Abs(dest)
	if err != nil {
		return nil, err
	}
	// Note which folders we create, to take them away again on failure.
	var created []string
	for p := dest; ; p = filepath.Dir(p) {
		if _, err := os.Stat(p); err == nil {
			break
		}
		created = append(created, p)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			for _, p := range created {
				os.Remove(p)
			}
		}
	}()
	stage, err := os.MkdirTemp(dest, ".unpack-") // same volume, so rename works
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	root, err := os.OpenRoot(stage)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	x := &extractor{root: root, left: max, seen: map[string]kind{}}
	if err := x.run(archive); err != nil {
		return nil, err
	}
	if err := x.install(stage, dest); err != nil {
		return nil, err
	}
	return x.paths, nil
}

func main() {
	max := flag.Int64("max-size", 1<<30, "most the unpacked files may take, in bytes")
	flag.Usage = func() { fmt.Fprintln(os.Stderr, "usage: unpack [-max-size BYTES] ARCHIVE DEST") }
	flag.Parse()
	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(1)
	}
	paths, err := unpack(flag.Arg(0), flag.Arg(1), *max)
	if err != nil {
		fmt.Fprintln(os.Stderr, "unpack:", err)
		os.Exit(1)
	}
	for _, p := range paths {
		fmt.Println(p)
	}
}
