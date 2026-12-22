// Package embed_test checks the guidance for embed.
package embed_test

import (
	"embed"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
)

//go:embed site
var plain embed.FS

//go:embed all:site
var all embed.FS

func TestHiddenFiles(t *testing.T) {
	for _, name := range []string{"site/_app/app.js", "site/.well-known/security.txt"} {
		if _, err := fs.Stat(plain, name); err == nil {
			t.Errorf("%s is embedded without all:", name)
		}
		if _, err := fs.Stat(all, name); err != nil {
			t.Error(err)
		}
	}
	if _, err := fs.Stat(plain, "site/index.html"); err != nil {
		t.Error(err)
	}
}

func get(h http.Handler, path string, header ...string) *http.Response {
	r := httptest.NewRequest("GET", path, nil)
	if len(header) == 2 {
		r.Header.Set(header[0], header[1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func TestServing(t *testing.T) {
	if r := get(http.FileServerFS(all), "/app.css"); r.StatusCode != http.StatusNotFound {
		t.Errorf("without Sub: %d", r.StatusCode)
	}
	site, err := fs.Sub(all, "site")
	if err != nil {
		t.Fatal(err)
	}
	files := http.FileServerFS(site)
	r := get(files, "/app.css")
	if r.StatusCode != http.StatusOK || r.Header.Get("Last-Modified") != "" || r.Header.Get("Etag") != "" {
		t.Errorf("%d %v; the card says there is no validator", r.StatusCode, r.Header)
	}
	const tag = `"abc"`
	tagged := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", tag)
		files.ServeHTTP(w, r)
	})
	if r := get(tagged, "/app.css", "If-None-Match", tag); r.StatusCode != http.StatusNotModified {
		t.Errorf("with an ETag: %d", r.StatusCode)
	}
}
