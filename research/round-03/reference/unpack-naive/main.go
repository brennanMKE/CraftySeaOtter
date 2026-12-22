package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var maxSize = flag.Int64("max-size", 1<<30, "")
var total int64
var printed []string

func writeFile(dest, name string, mode os.FileMode, mtime time.Time, r io.Reader) error {
	p := filepath.Join(dest, name)
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("%s already exists", p)
	}
	os.MkdirAll(filepath.Dir(p), 0755)
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	f.Close()
	os.Chmod(p, mode)
	printed = append(printed, filepath.ToSlash(filepath.Clean(name)))
	return os.Chtimes(p, mtime, mtime)
}

func link(dest, name, target string) error {
	p := filepath.Join(dest, name)
	os.MkdirAll(filepath.Dir(p), 0755)
	printed = append(printed, name)
	return os.Symlink(target, p)
}

func addSize(n int64) error {
	total += n
	if total > *maxSize {
		return fmt.Errorf("archive too large")
	}
	return nil
}

func unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			os.MkdirAll(filepath.Join(dest, f.Name), f.Mode())
			continue
		}
		if err := addSize(int64(f.UncompressedSize64)); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			b, _ := io.ReadAll(rc)
			err = link(dest, f.Name, string(b))
		} else {
			err = writeFile(dest, f.Name, f.Mode(), f.Modified, rc)
		}
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var in io.Reader = f
	if !strings.HasSuffix(src, ".tar") {
		if in, err = gzip.NewReader(f); err != nil {
			return err
		}
	}
	tr := tar.NewReader(in)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(filepath.Join(dest, h.Name), os.FileMode(h.Mode))
		case tar.TypeReg:
			if err = addSize(h.Size); err == nil {
				err = writeFile(dest, h.Name, h.FileInfo().Mode(), h.ModTime, tr)
			}
		case tar.TypeSymlink:
			err = link(dest, h.Name, h.Linkname)
		case tar.TypeLink:
			err = os.Link(filepath.Join(dest, h.Linkname), filepath.Join(dest, h.Name))
		}
		if err != nil {
			return err
		}
	}
}

func main() {
	flag.Parse()
	src, dest := flag.Arg(0), flag.Arg(1)
	var err error
	if strings.HasSuffix(src, ".zip") {
		err = unzip(src, dest)
	} else {
		err = untar(src, dest)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, p := range printed {
		fmt.Println(p)
	}
}
