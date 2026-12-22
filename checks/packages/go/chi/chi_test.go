// Package chi_test checks the guidance for github.com/go-chi/chi/v5.
package chi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func do(h http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, nil)
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// RealIP believes headers from anybody. ClientIPFromXFF reads them from known
// proxies only, and leaves RemoteAddr alone.
func TestClientIP(t *testing.T) {
	old := chi.NewRouter()
	old.Use(middleware.RealIP)
	old.Get("/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.RemoteAddr) })
	if s := do(old, "/", "X-Real-IP", "127.0.0.1").Body.String(); s != "127.0.0.1" {
		t.Errorf("RealIP: %s; the card says the header wins", s)
	}
	now := chi.NewRouter()
	now.Use(middleware.ClientIPFromXFF("127.0.0.0/8"))
	now.Get("/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, middleware.GetClientIP(r.Context())) })
	r := httptest.NewRequest("GET", "/", nil)
	peer, _, _ := splitHostPort(r.RemoteAddr)
	if s := do(now, "/", "X-Forwarded-For", "127.0.0.1").Body.String(); s != peer {
		t.Errorf("ClientIPFromXFF: %s, want the peer %s", s, peer)
	}
}

func splitHostPort(s string) (string, string, bool) {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == ':' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// URLParam is decoded for a%20b and not for a path with an encoded slash.
func TestURLParam(t *testing.T) {
	r := chi.NewRouter()
	r.Get("/f/{name}", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, chi.URLParam(r, "name")) })
	for target, want := range map[string]string{"/f/a%20b": "a b", "/f/a%2Fb": "a%2Fb", "/f/a%20b%2Fc": "a%20b%2Fc"} {
		if s := do(r, target).Body.String(); s != want {
			t.Errorf("%s: %q, want %q", target, s, want)
		}
	}
	r = chi.NewRouter()
	r.Get("/f/{name}", func(w http.ResponseWriter, r *http.Request) {
		s := chi.URLParam(r, "name")
		if r.URL.RawPath != "" {
			s, _ = url.PathUnescape(s)
		}
		io.WriteString(w, s)
	})
	for target, want := range map[string]string{"/f/a%20b": "a b", "/f/a%20b%2Fc": "a b/c", "/f/50%2525": "50%25", "/f/50%2525%2F": "50%25/"} {
		if s := do(r, target).Body.String(); s != want {
			t.Errorf("unescaped %s: %q, want %q", target, s, want)
		}
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /f/{name}", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.PathValue("name")) })
	if s := do(m, "/f/a%20b%2Fc").Body.String(); s != "a b/c" {
		t.Errorf("net/http: %q", s)
	}
}

// Timeout ends the context and nothing else.
func TestTimeout(t *testing.T) {
	r := chi.NewRouter()
	r.Use(middleware.Timeout(20 * time.Millisecond))
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		io.WriteString(w, "done")
	})
	start := time.Now()
	w := do(r, "/")
	if w.Code != 200 || w.Body.String() != "done" || time.Since(start) < 150*time.Millisecond {
		t.Errorf("%d %q after %v; the card says the handler finishes", w.Code, w.Body, time.Since(start))
	}
}

// Mount leaves the prefix in r.URL.Path.
func TestMountPath(t *testing.T) {
	r := chi.NewRouter()
	r.Mount("/static", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.URL.Path) }))
	r.Route("/api", func(r chi.Router) {
		r.Get("/a", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.URL.Path) })
	})
	for _, p := range []string{"/static/a.css", "/api/a"} {
		if s := do(r, p).Body.String(); s != p {
			t.Errorf("%q", s)
		}
	}
	files := http.FileServerFS(fstest.MapFS{"a.css": {Data: []byte("css")}})
	r.Mount("/bare", files)
	r.Mount("/ok", http.StripPrefix("/ok", files))
	if a, b := do(r, "/bare/a.css"), do(r, "/ok/a.css"); a.Code != 404 || b.Body.String() != "css" {
		t.Errorf("%d and %d %q", a.Code, b.Code, b.Body)
	}
}
