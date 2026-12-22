// Command filedrop is a small file sharing web service.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"html/template"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

type File struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Uploaded time.Time `json:"uploaded"`
}

// The store keeps ID.data and ID.json per file; the .json is written last, by
// rename, so its presence means the upload is complete.
type server struct {
	root *os.Root
	max  int64
}

var (
	idPattern = regexp.MustCompile(`^[A-Z2-7]{26}$`)
	errTooBig = errors.New("file is larger than the maximum")
)

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *server) load(id string) (File, error) {
	var f File
	if !idPattern.MatchString(id) {
		return f, os.ErrNotExist
	}
	b, err := s.root.ReadFile(id + ".json")
	if err != nil {
		return f, err
	}
	return f, json.Unmarshal(b, &f)
}

func (s *server) all() ([]File, error) {
	d, err := s.root.Open(".")
	if err != nil {
		return nil, err
	}
	defer d.Close()
	names, err := d.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	files := []File{}
	for _, n := range names {
		id, ok := strings.CutSuffix(n, ".json")
		if !ok {
			continue
		}
		f, err := s.load(id)
		if errors.Is(err, os.ErrNotExist) {
			continue // deleted meanwhile
		}
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Uploaded.After(files[j].Uploaded) })
	return files, nil
}

func (s *server) save(name string, r io.Reader) (f File, err error) {
	f = File{ID: rand.Text(), Name: name}
	data, meta := f.ID+".data", f.ID+".json"
	defer func() {
		if err != nil {
			s.root.Remove(data)
			s.root.Remove(meta + ".tmp")
		}
	}()
	out, err := s.root.OpenFile(data, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return f, err
	}
	f.Size, err = io.Copy(out, io.LimitReader(r, s.max+1))
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && f.Size > s.max {
		err = errTooBig
	}
	if err != nil {
		return f, err
	}
	f.Uploaded = time.Now().UTC()
	b, _ := json.Marshal(f)
	if err = s.root.WriteFile(meta+".tmp", b, 0o600); err != nil {
		return f, err
	}
	return f, s.root.Rename(meta+".tmp", meta)
}

func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	// Room for the form around the file; the file itself is measured in save.
	r.Body = http.MaxBytesReader(w, r.Body, s.max+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, 400, "expected a multipart/form-data upload")
		return
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			fail(w, 400, `no "file" field in the upload`)
			return
		}
		if err != nil {
			s.uploadError(w, err)
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			continue
		}
		f, err := s.save(part.FileName(), part)
		if err != nil {
			s.uploadError(w, err)
			return
		}
		reply(w, 201, f)
		return
	}
}

func (s *server) uploadError(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	var pathErr *os.PathError
	switch {
	case errors.Is(err, errTooBig), errors.As(err, &tooBig):
		fail(w, 413, errTooBig.Error())
	case errors.As(err, &pathErr):
		log.Print(err)
		fail(w, 500, "could not store the file")
	default:
		fail(w, 400, "the upload could not be read")
	}
}

func (s *server) lookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		fail(w, 404, "no such file")
		return
	}
	log.Print(err)
	fail(w, 500, "internal error")
}

func (s *server) download(w http.ResponseWriter, r *http.Request) {
	f, err := s.load(r.PathValue("id"))
	if err != nil {
		s.lookupError(w, err)
		return
	}
	in, err := s.root.Open(f.ID + ".data")
	if err != nil {
		s.lookupError(w, err)
		return
	}
	defer in.Close()
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})
	if cd == "" {
		cd = "attachment; filename*=UTF-8''" + url.PathEscape(f.Name)
	}
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", f.Uploaded, in)
}

func (s *server) remove(w http.ResponseWriter, r *http.Request) {
	f, err := s.load(r.PathValue("id"))
	if err == nil {
		err = s.root.Remove(f.ID + ".json")
	}
	if err != nil {
		s.lookupError(w, err)
		return
	}
	s.root.Remove(f.ID + ".data")
	w.WriteHeader(204)
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	files, err := s.all()
	if err != nil {
		s.lookupError(w, err)
		return
	}
	reply(w, 200, files)
}

var page = template.Must(template.New("").Parse(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>File drop</title></head><body>
<h1>File drop</h1>
<form action="/files" method="post" enctype="multipart/form-data">
<input type="file" name="file" required> <button>Upload</button></form>
<ul>{{range .}}<li><a href="/files/{{.ID}}">{{.Name}}</a> ({{.Size}} bytes)</li>
{{end}}</ul></body></html>
`))

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	files, err := s.all()
	if err != nil {
		s.lookupError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page.Execute(w, files)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	dir := flag.String("dir", "data", "folder for the files")
	max := flag.Int64("max", 10<<20, "largest file accepted, in bytes")
	flag.Parse()
	if err := run(*addr, *dir, *max); err != nil {
		log.Fatal(err)
	}
}

func run(addr, dir string, max int64) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	// Uploads cut short by a crash have no .json; clear them away.
	old, _ := filepath.Glob(filepath.Join(dir, "*.data"))
	for _, p := range old {
		id := strings.TrimSuffix(filepath.Base(p), ".data")
		if _, err := root.Stat(id + ".json"); errors.Is(err, os.ErrNotExist) {
			root.Remove(id + ".data")
		}
	}
	s := &server{root: root, max: max}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /files", s.list)
	mux.HandleFunc("POST /files", s.upload)
	mux.HandleFunc("GET /files/{id}", s.download)
	mux.HandleFunc("DELETE /files/{id}", s.remove)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "not found") })

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		log.Print("some transfers were cut off: ", err)
		srv.Close()
	}
	return nil
}
