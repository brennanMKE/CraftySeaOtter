package dataset

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// Fetcher reads files from a dataset root: the registry's CDN, a relay or a
// directory. path is relative and slash-separated. Nothing it returns is
// trusted; Sync checks every byte.
type Fetcher interface {
	Fetch(ctx context.Context, path string) (io.ReadCloser, error)
}

// HTTP fetches from a base URL.
type HTTP struct {
	Base   string       // such as https://cdn.example.com/registry
	Client *http.Client // nil means http.DefaultClient; set one to add credentials
}

// Fetch implements Fetcher.
func (h HTTP) Fetch(ctx context.Context, path string) (io.ReadCloser, error) {
	u, err := url.JoinPath(h.Base, path)
	if err != nil {
		return nil, fmt.Errorf("dataset: fetch: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("dataset: fetch: %w", err)
	}
	c := h.Client
	if c == nil {
		c = http.DefaultClient
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dataset: fetch: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		// Not res.Status, whose text is the server's own.
		return nil, fmt.Errorf("dataset: fetch %s: HTTP status %d", path, res.StatusCode)
	}
	return res.Body, nil
}

// Dir fetches from a local directory. It never reads outside it.
type Dir string

// Fetch implements Fetcher.
func (d Dir) Fetch(_ context.Context, path string) (io.ReadCloser, error) {
	f, err := os.OpenInRoot(string(d), filepath.FromSlash(path))
	if err != nil {
		return nil, fmt.Errorf("dataset: fetch: %w", err)
	}
	return f, nil
}
