package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Forge reports facts about public repos. Every method returns an error that
// matches ErrNotFound if the thing asked for does not exist.
type Forge interface {
	Repo(ctx context.Context, owner, name string) (*Repo, error)
	// Releases returns the most recent releases, newest first, drafts included
	// if the caller may see them.
	Releases(ctx context.Context, owner, name string) ([]Release, error)
	ReleaseByTag(ctx context.Context, owner, name, tag string) (*Release, error)
	// Tags lists a repo's tags with their commits, in no useful order. The list
	// can be cut short; then complete is false.
	Tags(ctx context.Context, owner, name string) (tags []TagRef, complete bool, err error)
	// Tag resolves a tag to its commit, through annotated tags.
	Tag(ctx context.Context, owner, name, tag string) (*Tag, error)
	CommitDate(ctx context.Context, owner, name, sha string) (time.Time, error)
	// Languages returns the bytes of code per language.
	Languages(ctx context.Context, owner, name string) (map[string]int64, error)
	// RootFiles lists the regular files in the root directory at ref. An empty ref
	// means the default branch.
	RootFiles(ctx context.Context, owner, name, ref string) ([]string, error)
	// File reads a small file. An empty ref means the default branch.
	File(ctx context.Context, owner, name, ref, path string) ([]byte, error)
	CommitsSince(ctx context.Context, owner, name string, since time.Time) (int, error)
	OpenPulls(ctx context.Context, owner, name string) (int, error)
}

// Repo is a repo as the forge reports it.
type Repo struct {
	ID          int64  // stays the same, like NodeID
	Owner, Name string // as the forge spells them; they differ from the request after a rename
	NodeID      string // stays the same when a repo is renamed or transferred
	Private     bool
	Archived    bool
	Fork        bool
	Description string
	License     string // SPDX id, or "" if the forge doesn't recognize one
	Topics      []string
	Stars       int
	Forks       int
	OpenIssues  int // includes open pull requests
	CreatedAt   time.Time
	PushedAt    time.Time
}

// Release is a release as the forge reports it.
type Release struct {
	Tag         string
	Draft       bool
	Prerelease  bool
	PublishedAt time.Time
}

// Tag is a resolved git tag.
type Tag struct {
	Commit string
	Date   time.Time // when an annotated tag was made; zero for a lightweight tag
}

// TagRef is a tag's name and the commit it leads to, through annotated tags.
type TagRef struct{ Name, Commit string }

// ErrNotFound means the forge has no such repo, release, tag or file, or doesn't
// let this client see it.
var ErrNotFound = errors.New("not found on the forge")

// ErrUnusable means the forge has the thing asked for, but it is too large or
// not a regular file.
var ErrUnusable = errors.New("too large, or not a regular file")

// RateLimitError means the forge refuses requests until Until.
type RateLimitError struct{ Until time.Time }

func (e *RateLimitError) Error() string {
	return "GitHub rate limit reached; try again after " + e.Until.UTC().Format(time.RFC3339)
}

// Cached is a response kept for conditional requests.
type Cached struct {
	ETag     string    `json:"etag,omitempty"`
	Link     string    `json:"link,omitempty"`
	Body     []byte    `json:"body,omitempty"`
	NotFound bool      `json:"not_found,omitempty"` // the answer was 404
	At       time.Time `json:"at"`                  // when the forge last confirmed it
}

// fresh reports whether the answer can be used without asking again. One from the
// future is not: the clock was wrong when it was kept, or is now.
func (c Cached) fresh(now time.Time, maxAge time.Duration) bool {
	age := now.Sub(c.At)
	return age >= 0 && age < maxAge
}

// Cache keeps responses by URL. A request answered with 304 costs nothing
// against GitHub's rate limit when it is authenticated. Implementations must be
// safe for concurrent use. A cache must not be shared between tokens that can
// see different repos.
type Cache interface {
	Get(url string) (Cached, bool)
	Put(url string, c Cached)
}

// MemoryCache is an unbounded Cache for one run of a job. The zero value is
// ready to use.
type MemoryCache struct{ m sync.Map }

func (c *MemoryCache) Get(url string) (Cached, bool) {
	v, ok := c.m.Load(url)
	if !ok {
		return Cached{}, false
	}
	return v.(Cached), true
}

func (c *MemoryCache) Put(url string, r Cached) { c.m.Store(url, r) }

const (
	maxResponse = 1 << 20
	maxReleases = 8 << 20 // release notes can be long
	maxFile     = 64 << 10

	releasesPerPage = 50
	releasePages    = 4
	tagsPerPage     = 100
	tagPages        = 10
	maxTagDepth     = 5
	maxRedirects    = 3
)

// GitHub reads facts from GitHub's REST API, and signals from its GraphQL API.
// It changes nothing there, never follows a redirect to another host, and limits the size of every response. It
// doesn't wait or retry: a rate limit is reported as a RateLimitError, and later
// calls fail with the same error, without a request, until it has passed. It is
// safe for concurrent use.
type GitHub struct {
	token   string
	base    *url.URL
	client  http.Client
	cache   Cache
	now     func() time.Time
	maxAge  time.Duration
	reserve int
	every   time.Duration
	mu      sync.Mutex
	blocked time.Time
	next    time.Time // the earliest time for the next request
	sent    int
}

// Options configures NewGitHub. The zero value is an anonymous client for
// api.github.com with a cache of its own.
type Options struct {
	Token   string            // optional; read access to public repos is enough
	BaseURL string            // default https://api.github.com; for tests
	Client  http.RoundTripper // default http.DefaultTransport
	Cache   Cache             // default a new MemoryCache
	Now     func() time.Time  // default time.Now
	// MaxAge is how long a cached answer is used without asking again. Zero means
	// that every answer is confirmed with a conditional request.
	MaxAge time.Duration
	// Interval is the least time between two requests.
	Interval time.Duration
	// Reserve is how many requests of the hourly limit to leave to others.
	// Below it the client behaves as if the limit were reached.
	Reserve int
}

// NewGitHub returns a client. The base URL must be https, except on loopback, so
// that a token is never sent in the clear.
func NewGitHub(o Options) (*GitHub, error) {
	if o.BaseURL == "" {
		o.BaseURL = "https://api.github.com"
	}
	base, err := parseBase(o.BaseURL)
	if err != nil {
		return nil, err
	}
	if strings.ContainsFunc(o.Token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return nil, errors.New("ingest: the GitHub token has invalid characters")
	}
	if o.Cache == nil {
		o.Cache = new(MemoryCache)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	g := &GitHub{token: o.Token, base: base, cache: o.Cache, now: o.Now, maxAge: o.MaxAge, reserve: o.Reserve, every: o.Interval}
	g.client = guardedClient(base, o.Client)
	return g, nil
}

func parseBase(s string) (*url.URL, error) {
	base, err := url.Parse(strings.TrimSuffix(s, "/"))
	if err != nil || base.Host == "" {
		return nil, errors.New("ingest: invalid base URL")
	}
	if h := base.Hostname(); base.Scheme != "https" && (base.Scheme != "http" || h != "127.0.0.1" && h != "::1" && h != "localhost") {
		return nil, errors.New("ingest: the base URL must be https")
	}
	return base, nil
}

// guardedClient never follows a redirect to another host.
func guardedClient(base *url.URL, t http.RoundTripper) http.Client {
	return http.Client{
		Transport: t,
		Timeout:   30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host {
				return errors.New("refused a redirect to another host")
			}
			if len(via) > maxRedirects {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

var (
	ownerRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	repoRE  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	shaRE   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	badRef  = regexp.MustCompile(`[\x00-\x20\x7f~^:?*\[\\]|\.\.|//|@\{|^/|/$`)
)

// ParseRepo splits "owner/name" and checks both parts.
func ParseRepo(s string) (owner, name string, err error) {
	owner, name, _ = strings.Cut(s, "/")
	return owner, name, checkRepo(owner, name)
}

func checkRepo(owner, name string) error {
	if !ownerRE.MatchString(owner) || !repoRE.MatchString(name) || name == "." || name == ".." {
		return errors.New("ingest: a repo must be named <owner>/<name>")
	}
	return nil
}

// escapePath escapes a tag or file path for use in a URL and keeps its slashes.
func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// Requests returns how many requests were sent.
func (g *GitHub) Requests() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sent
}

// admit waits for the next request's turn, or fails if a limit is in force.
func (g *GitHub) admit(ctx context.Context) error {
	g.mu.Lock()
	now := g.now()
	if now.Before(g.blocked) {
		defer g.mu.Unlock()
		return &RateLimitError{g.blocked}
	}
	wait := g.next.Sub(now)
	if wait < 0 {
		wait = 0
	}
	g.next = now.Add(wait + g.every)
	g.sent++
	g.mu.Unlock()
	if wait == 0 {
		return ctx.Err()
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (g *GitHub) block(until time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if until.After(g.blocked) {
		g.blocked = until
	}
}

// get requests /repos/<owner>/<name><path>. The path is already escaped.
func (g *GitHub) get(ctx context.Context, owner, name, path string, limit int64) (Cached, error) {
	if err := checkRepo(owner, name); err != nil {
		return Cached{}, err
	}
	what := "GitHub " + owner + "/" + name + path
	u := g.base.String() + "/repos/" + owner + "/" + name + path
	old, cached := g.cache.Get(u)
	if cached && old.fresh(g.now(), g.maxAge) {
		if old.NotFound {
			return Cached{}, fmt.Errorf("%s: %w", what, ErrNotFound)
		}
		return old, nil
	}
	if err := g.admit(ctx); err != nil {
		return Cached{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Cached{}, fmt.Errorf("%s: invalid request", what)
	}
	g.setHeaders(req)
	if cached = cached && !old.NotFound; cached && old.ETag != "" {
		req.Header.Set("If-None-Match", old.ETag)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return Cached{}, fmt.Errorf("%s: %w", what, err)
	}
	defer resp.Body.Close()

	now := g.now()
	wait, isLimit := rateLimit(resp, now, g.reserve)
	if isLimit {
		g.block(wait)
	}
	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusNotModified && cached:
		old.At = now
		if g.maxAge > 0 {
			g.cache.Put(u, old)
		}
		return old, nil
	case resp.StatusCode == http.StatusNotFound:
		if g.maxAge > 0 {
			g.cache.Put(u, Cached{NotFound: true, At: now})
		}
		return Cached{}, fmt.Errorf("%s: %w", what, ErrNotFound)
	case isLimit:
		return Cached{}, &RateLimitError{wait}
	default:
		return Cached{}, fmt.Errorf("%s: unexpected status %d", what, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return Cached{}, fmt.Errorf("%s: %w", what, err)
	}
	if int64(len(body)) > limit {
		return Cached{}, fmt.Errorf("%s: more than %d bytes: %w", what, limit, ErrUnusable)
	}
	c := Cached{ETag: resp.Header.Get("ETag"), Link: resp.Header.Get("Link"), Body: body, At: now}
	if c.ETag != "" || g.maxAge > 0 {
		g.cache.Put(u, c)
	}
	return c, nil
}

func (g *GitHub) setHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	// Old repos have two node ids. Always ask for the new form, so that a stored
	// id compares equal.
	req.Header.Set("X-Github-Next-Global-ID", "1")
	req.Header.Set("User-Agent", "otto-registry")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
}

// rateLimit reports until when the forge wants no more requests. GitHub answers
// 403 or 429 over the limit; the secondary limit may name no time, and its docs
// then ask for a wait of a minute.
func rateLimit(resp *http.Response, now time.Time, reserve int) (time.Time, bool) {
	refused := resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); refused && err == nil && s >= 0 {
		return now.Add(time.Duration(min(s, 86400)) * time.Second), true
	}
	if left, err := strconv.Atoi(resp.Header.Get("X-RateLimit-Remaining")); err == nil && left <= reserve {
		if s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			return time.Unix(s, 0), true
		}
	}
	return now.Add(time.Minute), resp.StatusCode == http.StatusTooManyRequests
}

func (g *GitHub) getJSON(ctx context.Context, owner, name, path string, limit int64, v any) error {
	c, err := g.get(ctx, owner, name, path, limit)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(c.Body, v); err != nil {
		return fmt.Errorf("GitHub %s/%s%s: unexpected response", owner, name, path)
	}
	return nil
}

func (g *GitHub) Repo(ctx context.Context, owner, name string) (*Repo, error) {
	var r struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
		NodeID      string `json:"node_id"`
		Private     *bool  `json:"private"`
		Archived    bool   `json:"archived"`
		Fork        bool   `json:"fork"`
		Description string `json:"description"`
		License     struct {
			SPDX string `json:"spdx_id"`
		} `json:"license"`
		Topics     []string  `json:"topics"`
		Stars      int       `json:"stargazers_count"`
		Forks      int       `json:"forks_count"`
		OpenIssues int       `json:"open_issues_count"`
		CreatedAt  time.Time `json:"created_at"`
		PushedAt   time.Time `json:"pushed_at"`
	}
	if err := g.getJSON(ctx, owner, name, "", maxResponse, &r); err != nil {
		return nil, err
	}
	if checkRepo(r.Owner.Login, r.Name) != nil || r.NodeID == "" || r.Private == nil {
		return nil, fmt.Errorf("GitHub %s/%s: unexpected response", owner, name)
	}
	if r.License.SPDX == "NOASSERTION" {
		r.License.SPDX = ""
	}
	return &Repo{
		ID: r.ID, Owner: r.Owner.Login, Name: r.Name, NodeID: r.NodeID,
		Private: *r.Private, Archived: r.Archived, Fork: r.Fork,
		Description: r.Description, License: r.License.SPDX, Topics: r.Topics,
		Stars: r.Stars, Forks: r.Forks, OpenIssues: r.OpenIssues,
		CreatedAt: r.CreatedAt, PushedAt: r.PushedAt,
	}, nil
}

type releaseJSON struct {
	Tag         string    `json:"tag_name"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"` // null for a draft
}

// Releases returns at most the 200 most recent releases.
func (g *GitHub) Releases(ctx context.Context, owner, name string) ([]Release, error) {
	var all []Release
	for page := 1; page <= releasePages; page++ {
		var rs []releaseJSON
		path := fmt.Sprintf("/releases?per_page=%d&page=%d", releasesPerPage, page)
		if err := g.getJSON(ctx, owner, name, path, maxReleases, &rs); err != nil {
			return nil, err
		}
		for _, r := range rs {
			all = append(all, Release(r))
		}
		if len(rs) < releasesPerPage {
			break
		}
	}
	return all, nil
}

func (g *GitHub) ReleaseByTag(ctx context.Context, owner, name, tag string) (*Release, error) {
	if tag == "" || badRef.MatchString(tag) {
		return nil, fmt.Errorf("ingest: invalid tag: %w", ErrNotFound)
	}
	var r releaseJSON
	if err := g.getJSON(ctx, owner, name, "/releases/tags/"+escapePath(tag), maxResponse, &r); err != nil {
		return nil, err
	}
	rel := Release(r)
	return &rel, nil
}

// Tags returns at most 1,000 tags.
func (g *GitHub) Tags(ctx context.Context, owner, name string) ([]TagRef, bool, error) {
	var all []TagRef
	for page := 1; page <= tagPages; page++ {
		var ts []struct {
			Name   string `json:"name"`
			Commit struct {
				SHA string `json:"sha"`
			} `json:"commit"`
		}
		path := fmt.Sprintf("/tags?per_page=%d&page=%d", tagsPerPage, page)
		if err := g.getJSON(ctx, owner, name, path, maxResponse, &ts); err != nil {
			return nil, false, err
		}
		for _, t := range ts {
			if t.Name == "" || !shaRE.MatchString(t.Commit.SHA) {
				return nil, false, fmt.Errorf("GitHub %s/%s%s: unexpected response", owner, name, path)
			}
			all = append(all, TagRef{t.Name, t.Commit.SHA})
		}
		if len(ts) < tagsPerPage {
			return all, true, nil
		}
	}
	return all, false, nil
}

func (g *GitHub) Tag(ctx context.Context, owner, name, tag string) (*Tag, error) {
	if tag == "" || badRef.MatchString(tag) {
		return nil, fmt.Errorf("ingest: invalid tag: %w", ErrNotFound)
	}
	type object struct {
		SHA  string `json:"sha"`
		Type string `json:"type"`
	}
	var ref struct {
		Ref    string `json:"ref"`
		Object object `json:"object"`
	}
	if err := g.getJSON(ctx, owner, name, "/git/ref/tags/"+escapePath(tag), maxResponse, &ref); err != nil {
		return nil, err
	}
	if ref.Ref != "refs/tags/"+tag {
		return nil, fmt.Errorf("GitHub %s/%s: asked for one tag, got another", owner, name)
	}
	t, obj := &Tag{}, ref.Object
	// An annotated tag is an object of its own, and can point at another one.
	for depth := 0; obj.Type == "tag" && depth < maxTagDepth && shaRE.MatchString(obj.SHA); depth++ {
		var ann struct {
			Object object `json:"object"`
			Tagger struct {
				Date time.Time `json:"date"`
			} `json:"tagger"`
		}
		if err := g.getJSON(ctx, owner, name, "/git/tags/"+obj.SHA, maxResponse, &ann); err != nil {
			return nil, err
		}
		if depth == 0 {
			t.Date = ann.Tagger.Date
		}
		obj = ann.Object
	}
	if obj.Type != "commit" || !shaRE.MatchString(obj.SHA) {
		return nil, fmt.Errorf("GitHub %s/%s: the tag does not point at a commit", owner, name)
	}
	t.Commit = obj.SHA
	return t, nil
}

func (g *GitHub) CommitDate(ctx context.Context, owner, name, sha string) (time.Time, error) {
	if !shaRE.MatchString(sha) {
		return time.Time{}, errors.New("ingest: invalid commit")
	}
	var c struct {
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	}
	err := g.getJSON(ctx, owner, name, "/git/commits/"+sha, maxResponse, &c)
	return c.Committer.Date, err
}

func (g *GitHub) Languages(ctx context.Context, owner, name string) (map[string]int64, error) {
	var m map[string]int64
	err := g.getJSON(ctx, owner, name, "/languages", maxResponse, &m)
	return m, err
}

func (g *GitHub) RootFiles(ctx context.Context, owner, name, ref string) ([]string, error) {
	var entries []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	path := "/contents"
	if ref != "" {
		path += "?ref=" + url.QueryEscape(ref)
	}
	if err := g.getJSON(ctx, owner, name, path, maxResponse, &entries); err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.Type == "file" {
			files = append(files, e.Name)
		}
	}
	return files, nil
}

func (g *GitHub) File(ctx context.Context, owner, name, ref, path string) ([]byte, error) {
	p := "/contents/" + escapePath(path)
	if ref != "" {
		p += "?ref=" + url.QueryEscape(ref)
	}
	var f struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  []byte `json:"content"` // base64; encoding/json skips the newlines
	}
	c, err := g.get(ctx, owner, name, p, maxResponse)
	if err != nil {
		return nil, err
	}
	// A directory is a list, which doesn't decode into f.
	if json.Unmarshal(c.Body, &f) != nil || f.Type != "file" || f.Encoding != "base64" || len(f.Content) > maxFile {
		return nil, fmt.Errorf("%s: %w", path, ErrUnusable)
	}
	return f.Content, nil
}

func (g *GitHub) CommitsSince(ctx context.Context, owner, name string, since time.Time) (int, error) {
	return g.count(ctx, owner, name, "/commits?per_page=1&since="+url.QueryEscape(since.UTC().Format(time.RFC3339)))
}

func (g *GitHub) OpenPulls(ctx context.Context, owner, name string) (int, error) {
	return g.count(ctx, owner, name, "/pulls?state=open&per_page=1")
}

var lastPageRE = regexp.MustCompile(`[?&]page=(\d+)[^>]*>; rel="last"`)

// count returns the length of a list from the number of its last page of one.
func (g *GitHub) count(ctx context.Context, owner, name, path string) (int, error) {
	c, err := g.get(ctx, owner, name, path, maxResponse)
	if err != nil {
		return 0, err
	}
	if m := lastPageRE.FindStringSubmatch(c.Link); m != nil {
		return strconv.Atoi(m[1])
	}
	var items []json.RawMessage
	if err := json.Unmarshal(c.Body, &items); err != nil {
		return 0, fmt.Errorf("GitHub %s/%s: unexpected response", owner, name)
	}
	return len(items), nil
}
