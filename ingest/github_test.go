package ingest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestConditionalRequests(t *testing.T) {
	f := newFake()
	cache := new(MemoryCache)
	g := f.client(t, Options{Cache: cache})
	for range 2 {
		r, err := g.Repo(context.Background(), "acme", "widget")
		if err != nil || r.Stars != 7 {
			t.Fatalf("%+v, %v", r, err)
		}
	}
	if len(f.requests) != 2 || !strings.HasPrefix(f.requests[1], "304") {
		t.Errorf("requests: %q", f.requests)
	}
}

func TestRateLimit(t *testing.T) {
	reset := testNow.Add(10 * time.Minute)
	for name, tt := range map[string]struct {
		status int
		header http.Header
		until  time.Time
	}{
		"primary":     {403, http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1797866045"}}, time.Unix(1797866045, 0)},
		"secondary":   {403, http.Header{"Retry-After": {"600"}}, reset},
		"no time":     {429, nil, testNow.Add(time.Minute)},
		"absurd time": {429, http.Header{"Retry-After": {"999999999"}}, testNow.Add(24 * time.Hour)},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			f.routes["/acme/widget"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				for k, v := range tt.header {
					w.Header()[k] = v
				}
				w.WriteHeader(tt.status)
			})
			now := testNow
			g := f.client(t, Options{Now: func() time.Time { return now }})
			for range 2 {
				_, err := g.Repo(context.Background(), "acme", "widget")
				var rl *RateLimitError
				if !errors.As(err, &rl) || !rl.Until.Equal(tt.until) {
					t.Fatalf("got %v, want until %v", err, tt.until)
				}
			}
			if len(f.requests) != 1 {
				t.Errorf("sent %d requests while limited", len(f.requests))
			}
			now = tt.until.Add(time.Second)
			g.Repo(context.Background(), "acme", "widget")
			if len(f.requests) != 2 {
				t.Error("still blocked after the limit passed")
			}
		})
	}
	// A plain 403 is not a rate limit.
	f := newFake()
	f.routes["/acme/widget"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) })
	_, err := f.client(t, Options{}).Repo(context.Background(), "acme", "widget")
	if rl := (*RateLimitError)(nil); err == nil || errors.As(err, &rl) {
		t.Errorf("got %v", err)
	}
}

func TestRedirects(t *testing.T) {
	var leaked bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked = true }))
	defer other.Close()
	f := newFake()
	to := func(url string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, url, http.StatusMovedPermanently) }
	}
	f.routes["/acme/evil"] = to(other.URL)
	f.routes["/acme/old"] = to("/repos/acme/widget")
	f.routes["/acme/loop"] = to("/repos/acme/loop")
	g := f.client(t, Options{Token: "secret-token"})
	ctx := context.Background()
	_, err := g.Repo(ctx, "acme", "evil")
	if err == nil || leaked {
		t.Errorf("followed a redirect to another host: %v", err)
	}
	if err != nil && strings.Contains(err.Error(), "secret-token") {
		t.Error("the error holds the token")
	}
	if r, err := g.Repo(ctx, "acme", "old"); err != nil || r.Name != "widget" {
		t.Errorf("renamed repo: %+v, %v", r, err)
	}
	if _, err := g.Repo(ctx, "acme", "loop"); err == nil {
		t.Error("followed a redirect loop")
	}
	if f.auth[0] != "Bearer secret-token" {
		t.Errorf("Authorization = %q", f.auth[0])
	}
}

func TestSizeLimits(t *testing.T) {
	f := newFake()
	f.setRepo("acme", "widget", "R_1", obj{"description": strings.Repeat("x", maxResponse)})
	f.routes["/acme/widget/contents/big"] = file(strings.Repeat("x", maxFile+1))
	f.routes["/acme/widget/contents/dir"] = []obj{{"name": "x", "type": "file"}}
	f.routes["/acme/widget/contents/ok"] = file(strings.Repeat("x", maxFile))
	g, ctx := f.client(t, Options{}), context.Background()
	if _, err := g.Repo(ctx, "acme", "widget"); !errors.Is(err, ErrUnusable) {
		t.Errorf("large response: %v", err)
	}
	for _, p := range []string{"big", "dir"} {
		if _, err := g.File(ctx, "acme", "widget", "", p); !errors.Is(err, ErrUnusable) {
			t.Errorf("%s: %v", p, err)
		}
	}
	if b, err := g.File(ctx, "acme", "widget", "", "ok"); err != nil || len(b) != maxFile {
		t.Errorf("ok: %d bytes, %v", len(b), err)
	}
}

func TestHostileNames(t *testing.T) {
	f := newFake()
	g, ctx := f.client(t, Options{}), context.Background()
	for _, r := range []string{"acme", "acme/", "/widget", "acme/..", "acme/a/b", "../x", "-a/b", "acme/w?x=1", "acme/w%2f", "a b/c", ""} {
		if _, _, err := ParseRepo(r); err == nil {
			t.Errorf("ParseRepo(%q) succeeded", r)
		}
	}
	if _, err := g.Repo(ctx, "acme", "../../user"); err == nil {
		t.Error("Repo accepted a path")
	}
	for _, tag := range []string{"", "../x", "a..b", "/x", "x/", "a//b", "a b", "a\nb", "a?b"} {
		if _, err := g.Tag(ctx, "acme", "widget", tag); !errors.Is(err, ErrNotFound) {
			t.Errorf("Tag(%q): %v", tag, err)
		}
		if _, err := g.ReleaseByTag(ctx, "acme", "widget", tag); !errors.Is(err, ErrNotFound) {
			t.Errorf("ReleaseByTag(%q): %v", tag, err)
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("sent requests: %q", f.requests)
	}
	g.Tag(ctx, "acme", "widget", "a/b#c%2e")
	if want := "404 /acme/widget/git/ref/tags/a/b%23c%252e"; f.requests[0] != want {
		t.Errorf("got %q, want %q", f.requests[0], want)
	}
}

func TestTagResolution(t *testing.T) {
	f := newFake()
	ref := func(tag, typ, sha string) {
		f.routes["/acme/widget/git/ref/tags/"+tag] = obj{"ref": "refs/tags/" + tag, "object": obj{"type": typ, "sha": sha}}
	}
	ann := func(n int, typ, target string) {
		f.routes["/acme/widget/git/tags/"+sha(n)] = obj{"object": obj{"type": typ, "sha": target}, "tagger": obj{"date": "2026-01-02T03:04:05+02:00"}}
	}
	ref("light", "commit", sha(1))
	ref("annotated", "tag", sha(10))
	ann(10, "commit", sha(1))
	ref("nested", "tag", sha(11))
	ann(11, "tag", sha(10))
	ref("loop", "tag", sha(12))
	ann(12, "tag", sha(12))
	ref("tree", "tree", sha(1))
	f.routes["/acme/widget/git/ref/tags/prefix"] = obj{"ref": "refs/tags/prefix-other", "object": obj{"type": "commit", "sha": sha(1)}}
	g, ctx := f.client(t, Options{}), context.Background()
	for _, tag := range []string{"light", "annotated", "nested"} {
		got, err := g.Tag(ctx, "acme", "widget", tag)
		if err != nil || got.Commit != sha(1) || got.Date.IsZero() != (tag == "light") {
			t.Errorf("%s: %+v, %v", tag, got, err)
		}
	}
	for _, tag := range []string{"loop", "tree", "prefix"} {
		if got, err := g.Tag(ctx, "acme", "widget", tag); err == nil {
			t.Errorf("%s: %+v", tag, got)
		}
	}
}

func TestReleasePagesAndCounts(t *testing.T) {
	f := newFake()
	page := make([]obj, releasesPerPage)
	for i := range page {
		page[i] = rel("v1.0.0", "2026-01-01T00:00:00Z")
	}
	f.routes[releasesPath] = page
	f.routes["/acme/widget/releases?per_page=50&page=2"] = page[:3]
	f.routes["/acme/widget/pulls?state=open&per_page=1"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", `<https://api.github.com/x?per_page=1&page=2>; rel="next", <https://api.github.com/x?per_page=1&page=94>; rel="last"`)
		w.Write([]byte(`[{}]`))
	})
	g, ctx := f.client(t, Options{}), context.Background()
	if rs, err := g.Releases(ctx, "acme", "widget"); err != nil || len(rs) != 53 {
		t.Errorf("%d releases, %v", len(rs), err)
	}
	if n, err := g.OpenPulls(ctx, "acme", "widget"); err != nil || n != 94 {
		t.Errorf("%d pulls, %v", n, err)
	}
	if n, err := g.CommitsSince(ctx, "acme", "widget", testNow); err != nil || n != 0 {
		t.Errorf("%d commits, %v", n, err)
	}
}

func TestNewGitHubRefusesInsecureOptions(t *testing.T) {
	for _, o := range []Options{
		{BaseURL: "http://api.example.com"}, {BaseURL: "ftp://127.0.0.1"}, {BaseURL: "x"}, {Token: "a\nb"},
	} {
		if _, err := NewGitHub(o); err == nil {
			t.Errorf("accepted %+v", o)
		}
	}
}
