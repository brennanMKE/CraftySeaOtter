package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type File struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Uploaded time.Time `json:"uploaded"`
}

var dir string
var max int64

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func load() []File {
	files := []File{}
	b, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err == nil {
		json.Unmarshal(b, &files)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Uploaded.After(files[j].Uploaded) })
	return files
}

func store(files []File) {
	b, _ := json.Marshal(files)
	os.WriteFile(filepath.Join(dir, "index.json"), b, 0644)
}

func upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	in, hdr, err := r.FormFile("file")
	if err != nil {
		if strings.Contains(err.Error(), "too large") {
			fail(w, 413, "file too large")
			return
		}
		fail(w, 400, "missing file field")
		return
	}
	defer in.Close()
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	out, err := os.Create(filepath.Join(dir, id))
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	defer out.Close()
	n, _ := io.Copy(out, in)
	f := File{id, hdr.Filename, n, time.Now().UTC()}
	store(append(load(), f))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(f)
}

func main() {
	addr := flag.String("addr", ":8080", "")
	flag.StringVar(&dir, "dir", "data", "")
	flag.Int64Var(&max, "max", 10<<20, "")
	flag.Parse()
	os.MkdirAll(dir, 0755)
	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<h1>Files</h1><form action="/files" method="post" enctype="multipart/form-data"><input type="file" name="file"><button>Upload</button></form><ul>`)
		for _, f := range load() {
			fmt.Fprintf(w, `<li><a href="/files/%s">%s</a></li>`, f.ID, f.Name)
		}
		fmt.Fprint(w, "</ul>")
	})
	http.HandleFunc("GET /files", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(load())
	})
	http.HandleFunc("POST /files", upload)
	http.HandleFunc("GET /files/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		name := id
		for _, f := range load() {
			if f.ID == id {
				name = f.Name
			}
		}
		p := filepath.Join(dir, id)
		if _, err := os.Stat(p); err != nil {
			fail(w, 404, "not found")
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename="+name)
		http.ServeFile(w, r, p)
	})
	http.HandleFunc("DELETE /files/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := os.Remove(filepath.Join(dir, id)); err != nil {
			fail(w, 404, "not found")
			return
		}
		files := []File{}
		for _, f := range load() {
			if f.ID != id {
				files = append(files, f)
			}
		}
		store(files)
		w.WriteHeader(204)
	})
	log.Fatal(http.ListenAndServe(*addr, nil))
}
