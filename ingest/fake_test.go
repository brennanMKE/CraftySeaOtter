package ingest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 21, 15, 4, 5, 0, time.UTC)

// fake is a GitHub API over a map from "/<owner>/<name><path>?<query>" to a JSON
// value. Paths it doesn't have are 404.
type fake struct {
	mu       sync.Mutex
	routes   map[string]any
	requests []string // "<status> <uri>"
	auth     []string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	uri := strings.TrimPrefix(r.URL.RequestURI(), "/repos")
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	status := 200
	defer func() { f.requests = append(f.requests, fmt.Sprintf("%d %s", status, uri)) }()
	v, ok := f.routes[uri]
	if !ok && (strings.Contains(uri, "/commits?") || strings.Contains(uri, "/pulls?") || strings.Contains(uri, "/tags?")) {
		v, ok = []any{}, true
	}
	if h, isHandler := v.(http.HandlerFunc); isHandler {
		h(w, r)
		return
	}
	if !ok {
		status = 404
		http.Error(w, `{"message":"Not Found"}`, status)
		return
	}
	body, _ := json.Marshal(v)
	sum := fnv.New64()
	sum.Write(body)
	etag := fmt.Sprintf(`W/"%x"`, sum.Sum64())
	if r.Header.Get("If-None-Match") == etag {
		status = 304
		w.WriteHeader(status)
		return
	}
	w.Header().Set("ETag", etag)
	w.Write(body)
}

func (f *fake) client(t *testing.T, o Options) *GitHub {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	o.BaseURL = srv.URL
	if o.Now == nil {
		o.Now = func() time.Time { return testNow }
	}
	g, err := NewGitHub(o)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func (f *fake) builder(t *testing.T) *Builder {
	g := f.client(t, Options{})
	p, err := NewGoProxy(Options{BaseURL: g.base.String() + "/proxy"})
	if err != nil {
		t.Fatal(err)
	}
	return &Builder{Forge: g, Modules: p, Now: func() time.Time { return testNow }}
}

func recorded(t *testing.T, name string) *fake {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{}
	if err := json.Unmarshal(data, &f.routes); err != nil {
		t.Fatal(err)
	}
	return f
}

type obj = map[string]any

// newFake returns a fake with one repo, acme/widget, and no releases.
func newFake() *fake {
	f := &fake{routes: map[string]any{
		"/acme/widget/languages": obj{"Go": 1000},
	}}
	f.setRepo("acme", "widget", "R_1", nil)
	f.releases()
	return f
}

func (f *fake) setRepo(owner, name, node string, extra obj) {
	r := obj{
		"id": 1, "name": name, "owner": obj{"login": owner}, "node_id": node, "private": false,
		"description": "Makes widgets.", "license": obj{"spdx_id": "MIT"},
		"stargazers_count": 7, "forks_count": 2, "open_issues_count": 3,
		"created_at": "2024-03-02T00:00:00Z", "pushed_at": "2026-12-18T00:00:00Z",
	}
	for k, v := range extra {
		r[k] = v
	}
	f.routes["/acme/widget"] = r
}

const releasesPath = "/acme/widget/releases?per_page=50&page=1"

func rel(tag, date string) obj {
	return obj{"tag_name": tag, "draft": false, "prerelease": false, "published_at": date}
}

func (f *fake) releases(rs ...obj) {
	if rs == nil {
		rs = []obj{}
	}
	f.routes[releasesPath] = rs
	for _, r := range rs {
		f.routes["/acme/widget/releases/tags/"+escapePath(r["tag_name"].(string))] = r
	}
}

func sha(n int) string { return fmt.Sprintf("%040x", n) }

// tag makes a lightweight tag at commit n with the given files.
func (f *fake) tag(tag string, n int, files map[string]string) {
	f.routes["/acme/widget/git/ref/tags/"+escapePath(tag)] = obj{"ref": "refs/tags/" + tag, "object": obj{"type": "commit", "sha": sha(n)}}
	list := []obj{{"name": "docs", "type": "dir"}}
	for name, content := range files {
		list = append(list, obj{"name": name, "type": "file"})
		f.routes["/acme/widget/contents/"+name+"?ref="+sha(n)] = file(content)
	}
	f.routes["/acme/widget/contents?ref="+sha(n)] = list
}

// module makes the Go module proxy name a version's commit.
func (f *fake) module(module, version, commit string) {
	f.routes["/proxy/"+escapeModule(module)+"/@v/"+version+".info"] = obj{"Version": version, "Origin": obj{"VCS": "git", "Hash": commit}}
}

// tagList makes the repo list its tags, at the commits tag gave them.
func (f *fake) tagList(tags ...string) {
	list := []obj{}
	for _, t := range tags {
		ref := f.routes["/acme/widget/git/ref/tags/"+escapePath(t)].(obj)
		list = append(list, obj{"name": t, "commit": obj{"sha": ref["object"].(obj)["sha"]}})
	}
	f.routes["/acme/widget/tags?per_page=100&page=1"] = list
}

func file(content string) obj {
	b := base64.StdEncoding.EncodeToString([]byte(content))
	return obj{"type": "file", "encoding": "base64", "content": b[:len(b)/2] + "\n" + b[len(b)/2:]}
}

func (f *fake) guidance(yaml string) {
	f.routes["/acme/widget/contents/.otto/guidance.yaml"] = file(yaml)
}

func goFiles(module string) map[string]string {
	return map[string]string{"go.mod": "module " + module + "\n\ngo 1.26\n", "README.md": "# Widget"}
}

func mustBuild(t *testing.T, b *Builder) *Result {
	t.Helper()
	res, err := b.Build(context.Background(), "acme", "widget")
	if err != nil {
		t.Fatal(err)
	}
	if ps := res.Card.Validate(); ps != nil {
		t.Fatal(ps)
	}
	if ps := res.Card.Check(checkPolicy(res)); ps != nil {
		t.Fatal(ps)
	}
	return res
}
