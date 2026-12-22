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
	"strings"
	"time"
	"unicode"
)

// Modules says which commit a Go module version was made from.
type Modules interface {
	// Commit returns the git commit that "go get module@version" fetches, for a
	// module at the root of its repo. It returns ErrNotFound if there is no such
	// version, and ErrNoOrigin if its commit isn't known.
	Commit(ctx context.Context, module, version string) (string, error)
}

// ErrNoOrigin means the module proxy doesn't say where a version came from, which
// is so for versions it fetched long ago, or that it isn't at the root of a repo.
var ErrNoOrigin = errors.New("the Go module proxy does not know the version's commit")

// GoProxy asks the Go module proxy, which is where "go get" gets its code. It
// contacts only that host: a vanity path's own server, whose name comes from
// untrusted data, is never asked.
type GoProxy struct {
	base   *url.URL
	client http.Client
	cache  Cache
	maxAge time.Duration
	now    func() time.Time
}

// NewGoProxy returns a client. It uses the BaseURL (default
// https://proxy.golang.org), Client, Cache, MaxAge and Now of the options.
func NewGoProxy(o Options) (*GoProxy, error) {
	if o.BaseURL == "" {
		o.BaseURL = "https://proxy.golang.org"
	}
	base, err := parseBase(o.BaseURL)
	if err != nil {
		return nil, err
	}
	if o.Cache == nil {
		o.Cache = new(MemoryCache)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &GoProxy{base: base, client: guardedClient(base, o.Client), cache: o.Cache, maxAge: o.MaxAge, now: o.Now}, nil
}

var proxyVersionRE = regexp.MustCompile(`^v[0-9A-Za-z.-]+$`)

func (p *GoProxy) Commit(ctx context.Context, module, version string) (string, error) {
	if !goPathRE.MatchString(module) || !proxyVersionRE.MatchString(version) {
		return "", fmt.Errorf("ingest: invalid module version: %w", ErrNotFound)
	}
	u := p.base.String() + "/" + escapeModule(module) + "/@v/" + version + ".info"
	c, ok := p.cache.Get(u)
	if !ok || p.now().Sub(c.At) >= p.maxAge {
		var err error
		if c, err = p.fetch(ctx, u); err != nil {
			return "", fmt.Errorf("Go module proxy, %s@%s: %w", module, version, err)
		}
		p.cache.Put(u, c)
	}
	if c.NotFound {
		return "", fmt.Errorf("Go module proxy, %s@%s: %w", module, version, ErrNotFound)
	}
	var info struct {
		Version string
		Origin  struct{ VCS, Hash, Subdir string }
	}
	if json.Unmarshal(c.Body, &info) != nil || info.Version != version {
		return "", fmt.Errorf("Go module proxy, %s@%s: unexpected response", module, version)
	}
	if o := info.Origin; o.VCS != "git" || o.Subdir != "" || !shaRE.MatchString(o.Hash) {
		return "", ErrNoOrigin
	}
	return info.Origin.Hash, nil
}

func (p *GoProxy) fetch(ctx context.Context, u string) (Cached, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Cached{}, errors.New("invalid request")
	}
	req.Header.Set("User-Agent", "otto-registry")
	resp, err := p.client.Do(req)
	if err != nil {
		return Cached{}, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return Cached{NotFound: true, At: p.now()}, nil
	default:
		return Cached{}, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
	if err != nil {
		return Cached{}, err
	}
	if len(body) > maxFile {
		return Cached{}, ErrUnusable
	}
	return Cached{Body: body, At: p.now()}, nil
}

// escapeModule writes a module path as the proxy protocol wants it: a capital
// letter becomes an exclamation mark and the small letter.
func escapeModule(module string) string {
	var b strings.Builder
	for _, r := range module {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
