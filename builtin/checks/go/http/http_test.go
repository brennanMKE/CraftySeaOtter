// Package http_test checks the guidance for net/http.
package http_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedirectForwardsCustomHeaders(t *testing.T) {
	var got http.Header
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header }))
	defer other.Close()
	target := strings.Replace(other.URL, "127.0.0.1", "localhost", 1) // another host name
	api := httptest.NewServer(http.RedirectHandler(target, http.StatusFound))
	defer api.Close()

	send := func(c *http.Client) {
		t.Helper()
		got = nil
		r, _ := http.NewRequest("GET", api.URL, nil)
		r.Header.Set("Authorization", "Bearer secret")
		r.Header.Set("X-Api-Key", "secret")
		resp, err := c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	send(&http.Client{})
	if got.Get("Authorization") != "" || got.Get("X-Api-Key") != "secret" {
		t.Errorf("the other host got %v", got)
	}
	send(&http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}})
	if got != nil {
		t.Errorf("CheckRedirect let %v through", got)
	}
}

func TestParseMultipartFormIsNoLimit(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp) // Windows
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "a.bin")
	part.Write(make([]byte, 1<<20))
	form.Close()

	upload := func(limit bool) (size int64, err error) {
		r := httptest.NewRequest("POST", "/", bytes.NewReader(body.Bytes()))
		r.Header.Set("Content-Type", form.FormDataContentType())
		if limit {
			r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, 1<<10)
		}
		if err := r.ParseMultipartForm(1 << 10); err != nil {
			return 0, err
		}
		defer r.MultipartForm.RemoveAll()
		if files, _ := os.ReadDir(tmp); len(files) != 1 {
			t.Errorf("%d temporary files", len(files))
		}
		return r.MultipartForm.File["file"][0].Size, nil
	}
	if size, err := upload(false); err != nil || size != 1<<20 {
		t.Errorf("1 MiB with maxMemory 1 KiB: %d, %v", size, err)
	}
	_, err := upload(true)
	if _, ok := errors.AsType[*http.MaxBytesError](err); !ok {
		t.Errorf("with MaxBytesReader: %v", err)
	}
}

func serve(t *testing.T, h http.Handler) (*http.Server, string, chan error) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: h}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(l) }()
	return srv, "http://" + l.Addr().String(), served
}

func TestServeReturnsBeforeShutdownIsDone(t *testing.T) {
	started, release := make(chan bool), make(chan bool)
	srv, addr, served := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- true
		<-release
		io.WriteString(w, "done")
	}))
	body := make(chan string, 1)
	go func() {
		resp, err := http.Get(addr)
		if err != nil {
			body <- err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		body <- string(b)
	}()
	<-started
	shutdown := make(chan error, 1)
	go func() { shutdown <- srv.Shutdown(context.Background()) }()
	if err := <-served; err != http.ErrServerClosed {
		t.Errorf("Serve: %v", err)
	}
	select {
	case <-shutdown:
		t.Error("Shutdown returned with a request running")
	default: // main would exit here and cut the request off
	}
	release <- true
	if err := <-shutdown; err != nil {
		t.Error(err)
	}
	if b := <-body; b != "done" {
		t.Errorf("body %q", b)
	}
}

func TestShutdownLeavesStreamsOpen(t *testing.T) {
	stopping := make(chan struct{})
	started := make(chan bool)
	srv, addr, _ := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		started <- true
		select {
		case <-r.Context().Done():
		case <-stopping:
		}
	}))
	go func() {
		if resp, err := http.Get(addr); err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := srv.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Shutdown with an open stream: %v", err)
	}
	close(stopping)
	if err := srv.Shutdown(t.Context()); err != nil {
		t.Errorf("after the handler saw the signal: %v", err)
	}
}

// noHidden refuses names with a part that starts with a dot, and has no
// directory listings.
type noHidden struct{ http.FileSystem }

func (n noHidden) Open(name string) (http.File, error) {
	for p := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(p, ".") {
			return nil, os.ErrNotExist
		}
	}
	return n.FileSystem.Open(name)
}

func TestFileServerServesHiddenFilesAndListings(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("KEY=secret"), 0o600)
	get := func(fsys http.FileSystem, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		http.FileServer(fsys).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if w := get(http.Dir(dir), "/.env"); w.Body.String() != "KEY=secret" {
		t.Errorf("/.env: %d", w.Code)
	}
	if w := get(http.Dir(dir), "/"); !strings.Contains(w.Body.String(), ".env") {
		t.Errorf("listing: %s", w.Body)
	}
	if w := get(noHidden{http.Dir(dir)}, "/.env"); w.Code != http.StatusNotFound {
		t.Errorf("wrapped: %d", w.Code)
	}
}

func TestTimeoutsCoverTheWholeBody(t *testing.T) {
	stream := func(extend bool) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := http.NewResponseController(w)
			for range 6 {
				if extend {
					c.SetWriteDeadline(time.Now().Add(time.Second))
				}
				io.WriteString(w, "x")
				c.Flush()
				time.Sleep(50 * time.Millisecond)
			}
		})
	}
	read := func(h http.Handler, server, client time.Duration) (int, error) {
		srv := httptest.NewUnstartedServer(h)
		srv.Config.WriteTimeout = server
		srv.Start()
		defer srv.Close()
		resp, err := (&http.Client{Timeout: client}).Get(srv.URL)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return len(b), err
	}
	if n, err := read(stream(false), 120*time.Millisecond, 0); err == nil {
		t.Errorf("WriteTimeout: %d bytes, no error", n)
	}
	if n, err := read(stream(true), 120*time.Millisecond, 0); err != nil || n != 6 {
		t.Errorf("SetWriteDeadline: %d bytes, %v", n, err)
	}
	if n, err := read(stream(false), 0, 120*time.Millisecond); err == nil {
		t.Errorf("Client.Timeout: %d bytes, no error", n)
	}
}

func TestCrossOriginProtection(t *testing.T) {
	h := http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	code := func(method string, header ...string) int {
		r := httptest.NewRequest(method, "https://app.example/", nil)
		if len(header) == 2 {
			r.Header.Set(header[0], header[1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, c := range []struct {
		want int
		got  int
	}{
		{403, code("POST", "Sec-Fetch-Site", "cross-site")},
		{403, code("POST", "Origin", "https://evil.example")},
		{200, code("POST", "Sec-Fetch-Site", "same-origin")},
		{200, code("POST")}, // not a browser
		{200, code("GET", "Sec-Fetch-Site", "cross-site")},
	} {
		if c.got != c.want {
			t.Errorf("got %d, want %d", c.got, c.want)
		}
	}
}
