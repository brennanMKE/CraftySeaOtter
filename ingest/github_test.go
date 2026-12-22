package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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

func TestDiskCacheAndMaxAge(t *testing.T) {
	f := newFake()
	dir, now := t.TempDir(), testNow
	ctx := context.Background()
	fetch := func() {
		t.Helper()
		g := f.client(t, Options{Cache: DiskCache(dir), MaxAge: time.Hour, Now: func() time.Time { return now }})
		// Each client has a base URL of its own here, so give it the same one.
		g.base.Host = "127.0.0.1:1"
		g.client.Transport = handlerTransport{f}
		if r, err := g.Repo(ctx, "acme", "widget"); err != nil || r.Stars != 7 {
			t.Fatalf("%+v, %v", r, err)
		}
		if _, err := g.File(ctx, "acme", "widget", "", "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing file: %v", err)
		}
	}
	fetch()
	fetch() // from disk, the 404 too
	if len(f.requests) != 2 {
		t.Errorf("requests %q", f.requests)
	}
	now = now.Add(2 * time.Hour)
	fetch()
	if len(f.requests) != 4 || f.requests[2] != "304 /acme/widget" {
		t.Errorf("requests %q", f.requests)
	}
	fetch() // the 304 made it fresh again
	if len(f.requests) != 4 {
		t.Errorf("requests %q", f.requests)
	}
	// Damaged files count as absent.
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, p := range files {
		os.WriteFile(p, []byte("{"), 0o600)
	}
	fetch()
	if len(files) != 2 || len(f.requests) != 6 {
		t.Errorf("%d files, requests %q", len(files), f.requests)
	}
}

type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	t.h.ServeHTTP(w, r)
	res := w.Result()
	res.Request = r
	return res, nil
}

func TestReserveAndInterval(t *testing.T) {
	f := newFake()
	f.routes["/acme/widget/languages"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "1000")
		w.Header().Set("X-RateLimit-Reset", "1797866045")
		w.Write([]byte("{}"))
	})
	ctx := context.Background()
	g := f.client(t, Options{Reserve: 1000})
	if _, err := g.Languages(ctx, "acme", "widget"); err != nil {
		t.Fatalf("the last answer was thrown away: %v", err)
	}
	var limit *RateLimitError
	if _, err := g.Repo(ctx, "acme", "widget"); !errors.As(err, &limit) || g.Requests() != 1 {
		t.Errorf("used the reserve: %v, %d requests", err, g.Requests())
	}

	g = f.client(t, Options{Interval: time.Hour})
	if _, err := g.Repo(ctx, "acme", "widget"); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	if _, err := g.Languages(short, "acme", "widget"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("did not wait: %v", err)
	}
}

func TestSignalsBatches(t *testing.T) {
	const repo = `{"id":"R_1","name":"Widget","owner":{"login":"Acme"},"stargazerCount":7,"forkCount":2,
		"createdAt":"2024-03-02T00:00:00Z","pushedAt":"2026-12-18T00:00:00Z","issues":{"totalCount":3},
		"defaultBranchRef":{"target":{"history":{"totalCount":84}}},"releases":{"nodes":%s},"refs":{"nodes":%s}}`
	const releases = `[{"publishedAt":"2026-12-01T00:00:00Z","tagName":"v1.1.0"},{"publishedAt":"2026-12-02T00:00:00Z","tagName":"v2.0.0-rc.1"},
		{"publishedAt":"2026-12-03T00:00:00Z","tagName":"v2","isPrerelease":true},{"publishedAt":null,"isDraft":true,"tagName":"v3"},
		{"publishedAt":"2024-12-01T00:00:00Z","tagName":"v1.0.0"}]`
	const refs = `[{"name":"v1.0.0","target":{"committedDate":"2026-10-01T00:00:00Z"}},{"name":"v0.9.0","target":{"tagger":{"date":"2026-09-01T00:00:00Z"}}},
		{"name":"nightly","target":{"committedDate":"2026-12-20T00:00:00Z"}}]`
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Query     string
			Variables map[string]string
		}
		if r.Method != "POST" || r.URL.Path != "/graphql" || json.NewDecoder(r.Body).Decode(&q) != nil {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		n := len(q.Variables) / 2
		tags := strings.Contains(q.Query, "refs(")
		sizes = append(sizes, n)
		if n > 30 {
			w.WriteHeader(502) // too much to compute
			return
		}
		if strings.Contains(q.Query, "acme") || !tags && q.Variables["since"] != "2026-09-22T00:00:00Z" {
			t.Errorf("query %s, since %s", q.Query, q.Variables["since"])
		}
		var parts []string
		for i := range n {
			body := "null"
			switch q.Variables[fmt.Sprintf("n%d", i)] {
			case "released":
				body = fmt.Sprintf(repo, releases, refs)
			case "tagged":
				body = fmt.Sprintf(repo, "[]", "[]")
				if tags {
					body = `{"refs":{"nodes":` + refs + `}}`
				}
			case "secret":
				body = `{"id":"R_2","isPrivate":true}`
			}
			parts = append(parts, fmt.Sprintf(`"r%d":%s`, i, body))
		}
		fmt.Fprintf(w, `{"data":{%s},"errors":[{"type":"NOT_FOUND"}]}`, strings.Join(parts, ","))
	}))
	defer srv.Close()
	repos := []string{"acme/released", "acme/tagged", "acme/secret"}
	for i := range 57 {
		repos = append(repos, fmt.Sprintf("acme/gone%d", i))
	}
	g, err := NewGitHub(Options{BaseURL: srv.URL, Token: "t", Now: func() time.Time { return testNow }})
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.Signals(context.Background(), repos)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sizes, []int{50, 25, 25, 10, 1}) || len(got) != 2 {
		t.Errorf("batches %v, %d results", sizes, len(got))
	}
	r := got["acme/released"]
	if r.PackageID != "acme/widget" || r.Releases12m != 1 || r.LastReleaseDate != "2026-12-01" || r.Commits90d != 84 || r.OpenIssues != 3 || r.RepoNodeID != "R_1" {
		t.Errorf("%+v", r)
	}
	if r := got["acme/tagged"]; r.Releases12m != 2 || r.LastReleaseDate != "2026-10-01" {
		t.Errorf("%+v", r)
	}
	if _, err := g.Signals(context.Background(), []string{`a/b"){x}`}); err == nil {
		t.Error("accepted a hostile name")
	}
	if g, err = NewGitHub(Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Signals(context.Background(), repos); err == nil {
		t.Error("asked without a token")
	}
}

func TestCacheFromTheFuture(t *testing.T) {
	f, c := newFake(), new(MemoryCache)
	f.module("example.com/x", "v1.0.0", sha(1))
	base := f.client(t, Options{}).base.String()
	ask := func(at time.Time, want int) {
		t.Helper()
		clock := func() time.Time { return at }
		g, err := NewGitHub(Options{BaseURL: base, Cache: c, MaxAge: time.Hour, Now: clock})
		if err != nil {
			t.Fatal(err)
		}
		p, err := NewGoProxy(Options{BaseURL: base + "/proxy", Cache: c, MaxAge: time.Hour, Now: clock})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := g.Repo(context.Background(), "acme", "widget"); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Commit(context.Background(), "example.com/x", "v1.0.0"); err != nil {
			t.Fatal(err)
		}
		if len(f.requests) != want {
			t.Errorf("%d requests, want %d", len(f.requests), want)
		}
	}
	ask(testNow.AddDate(1, 0, 0), 2)
	ask(testNow, 4)
	ask(testNow, 4)
}
