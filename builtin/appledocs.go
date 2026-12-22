package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	appleDocs     = "https://developer.apple.com/documentation/"
	appleDocsData = "https://developer.apple.com/tutorials/data/documentation/"
	maxAppleDoc   = 32 << 20
)

// ErrNotFound means that the vendor's index has no such entry.
var ErrNotFound = errors.New("not in the index")

// AppleDocs reads pages of Apple's documentation index through a cache on disk.
// It sends one request at a time, waits between requests, backs off when the
// server asks, and stops at a request limit.
type AppleDocs struct {
	Dir     string // cache; keep it outside the repo
	Offline bool   // use only the cache
	Refresh bool   // fetch pages again even if they are cached
	Max     int    // most requests to send, retries included

	Client *http.Client        // nil means a client with a timeout
	Sleep  func(time.Duration) // nil means time.Sleep
	base   string              // tests replace the server
	sent   int
}

// Requests returns the number of requests sent.
func (d *AppleDocs) Requests() int { return d.sent }

var appleNameRE = regexp.MustCompile(`^[a-z0-9_]+(/[a-z0-9_-]+)*$`)

// get returns the index page for a documentation path, or ErrNotFound.
func (d *AppleDocs) get(ctx context.Context, name string) ([]byte, error) {
	if !appleNameRE.MatchString(name) {
		return nil, fmt.Errorf("%q is not a documentation path", name)
	}
	file := filepath.Join(d.Dir, strings.ReplaceAll(name, "/", "."))
	if !d.Refresh {
		b, err := os.ReadFile(file + ".json")
		if err == nil {
			return b, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if _, err := os.Stat(file + ".missing"); err == nil {
			return nil, ErrNotFound
		}
	}
	if d.Offline {
		return nil, errors.New("not in the cache, and offline")
	}
	b, err := d.fetch(ctx, name)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if err := os.MkdirAll(d.Dir, 0o755); err != nil {
		return nil, err
	}
	keep, drop := file+".json", file+".missing"
	if errors.Is(err, ErrNotFound) {
		keep, drop = drop, keep
	}
	if err := os.Remove(drop); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := os.WriteFile(keep, b, 0o644); err != nil {
		return nil, err
	}
	return b, err
}

func (d *AppleDocs) fetch(ctx context.Context, name string) ([]byte, error) {
	const attempts = 4
	client, sleep, base := d.Client, d.Sleep, d.base
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	if sleep == nil {
		sleep = time.Sleep
	}
	if base == "" {
		base = appleDocsData
	}
	wait := time.Second // between requests; doubles on every retry
	var last error
	for range attempts {
		if d.sent >= d.Max {
			return nil, fmt.Errorf("the limit of %d requests is reached", d.Max)
		}
		if d.sent > 0 {
			sleep(wait)
		}
		d.sent++
		b, status, retryAfter, err := send(ctx, client, base+name+".json")
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err != nil:
			last = err
		case status == http.StatusOK:
			if !json.Valid(b) {
				return nil, errors.New("the server sent something other than JSON")
			}
			return b, nil
		case status == http.StatusNotFound:
			return nil, ErrNotFound
		case status == http.StatusTooManyRequests || status >= 500:
			last = fmt.Errorf("the server answered %d", status)
		default:
			return nil, fmt.Errorf("the server answered %d", status)
		}
		wait = max(wait*2, min(retryAfter, time.Minute))
	}
	return nil, last
}

func send(ctx context.Context, client *http.Client, url string) (body []byte, status int, retryAfter time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, 0, err
	}
	req.Header.Set("User-Agent", "otto-builtin")
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, 0, err
	}
	defer resp.Body.Close()
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		retryAfter = time.Duration(s) * time.Second
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxAppleDoc+1))
	if err == nil && len(body) > maxAppleDoc {
		err = errors.New("the page is too large")
	}
	return body, resp.StatusCode, retryAfter, err
}

// applePage is the part of an index page that cards use.
type applePage struct {
	Abstract []appleInline `json:"abstract"`
	Metadata struct {
		Title      string `json:"title"`
		ExternalID string `json:"externalID"` // a framework's module name, or a symbol's USR
		SymbolKind string `json:"symbolKind"` // "module" for a framework
		Modules    []struct {
			Name string `json:"name"`
		} `json:"modules"`
		Platforms []applePlatform `json:"platforms"`
	} `json:"metadata"`
	References map[string]struct {
		Title string `json:"title"`
	} `json:"references"`
}

type applePlatform struct {
	Name         string `json:"name"`
	IntroducedAt string `json:"introducedAt"`
	DeprecatedAt string `json:"deprecatedAt"`
	ObsoletedAt  string `json:"obsoletedAt"`
	Deprecated   bool   `json:"deprecated"`
	Unavailable  bool   `json:"unavailable"`
	Beta         bool   `json:"beta"`
}

type appleInline struct {
	Type          string        `json:"type"`
	Text          string        `json:"text"`
	Code          string        `json:"code"`
	Identifier    string        `json:"identifier"`
	InlineContent []appleInline `json:"inlineContent"`
}

// plain returns the abstract as text.
func (p *applePage) plain(in []appleInline) string {
	var b strings.Builder
	for _, i := range in {
		b.WriteString(i.Text)
		b.WriteString(i.Code)
		if i.Type == "reference" {
			b.WriteString(p.References[i.Identifier].Title)
		}
		b.WriteString(p.plain(i.InlineContent))
	}
	return b.String()
}

func (p *applePage) framework() bool { return p.Metadata.SymbolKind == "module" }

// module returns the name to import.
func (p *applePage) module() string {
	if p.framework() {
		return p.Metadata.ExternalID
	}
	if len(p.Metadata.Modules) > 0 {
		return p.Metadata.Modules[0].Name
	}
	return ""
}
