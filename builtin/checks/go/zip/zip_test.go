// Package zip_test checks the guidance for archive/zip.
package zip_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func archive(t *testing.T, write func(*zip.Writer)) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	write(w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func read(t *testing.T, b []byte) *zip.Reader {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTraversal(t *testing.T) {
	b := archive(t, func(w *zip.Writer) {
		f, _ := w.Create("../evil")
		f.Write([]byte("x"))
	})
	name := read(t, b).File[0].Name // no error, name unchanged
	if name != "../evil" {
		t.Errorf("name %q", name)
	}
	dir := filepath.Join(t.TempDir(), "out")
	os.Mkdir(dir, 0o755)
	if filepath.Dir(filepath.Join(dir, name)) == dir {
		t.Error("Join kept it inside")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if f, err := root.Create(name); err == nil {
		f.Close()
		t.Error("Root created a file outside")
	}
}

func TestDeclaredSizeIsEnforced(t *testing.T) {
	const size = 1 << 20
	b := archive(t, func(w *zip.Writer) {
		f, _ := w.Create("bomb")
		f.Write(make([]byte, size))
	})
	if len(b) > size/100 {
		t.Errorf("the archive has %d bytes", len(b))
	}
	unpack := func(b []byte) (uint64, int64, error) {
		f := read(t, b).File[0]
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		n, err := io.Copy(io.Discard, r)
		return f.UncompressedSize64, n, err
	}
	if declared, n, err := unpack(b); declared != size || n != size || err != nil {
		t.Errorf("no limit: declared %d, copied %d, %v", declared, n, err)
	}
	// An archive that lies about the size can't unpack to more than it says.
	i := bytes.Index(b, []byte("PK\x01\x02")) // central directory
	binary.LittleEndian.PutUint32(b[i+24:], 10)
	if declared, n, err := unpack(b); declared != 10 || n > 10 || err != zip.ErrFormat {
		t.Errorf("declared %d, copied %d, %v", declared, n, err)
	}
}

func TestCreateHeaderStores(t *testing.T) {
	data := make([]byte, 1<<16)
	size := func(h *zip.FileHeader) uint64 {
		b := archive(t, func(w *zip.Writer) {
			f, err := w.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			f.Write(data)
		})
		return read(t, b).File[0].CompressedSize64
	}
	if n := size(&zip.FileHeader{Name: "a"}); n != 1<<16 {
		t.Errorf("default: %d", n)
	}
	if n := size(&zip.FileHeader{Name: "a", Method: zip.Deflate}); n > 1000 {
		t.Errorf("Deflate: %d", n)
	}

	fsys := fstest.MapFS{"d/a": {Data: data}}
	info, err := fsys.Stat("d/a")
	if err != nil {
		t.Fatal(err)
	}
	if h, err := zip.FileInfoHeader(info); err != nil || h.Name != "a" || h.Method != zip.Store {
		t.Errorf("FileInfoHeader: %+v, %v", h, err)
	}
	b := archive(t, func(w *zip.Writer) {
		if err := w.AddFS(fsys); err != nil {
			t.Error(err)
		}
	})
	for _, f := range read(t, b).File {
		if f.Name == "d/a" && f.Method != zip.Deflate {
			t.Error("AddFS stored the file")
		}
	}
}
