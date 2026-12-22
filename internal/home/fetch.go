package home

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
)

// ErrUnreachable means that a source didn't deliver a file: no network, no such
// file, or a connection that broke. Trying again later can help.
var ErrUnreachable = errors.New("the source can't be read")

// CheckURL checks where a source points: an https URL without credentials, a
// query or a fragment, or an absolute path. Plain http is only for this machine,
// where nobody in between can watch or change it.
func CheckURL(s string) error {
	if filepath.IsAbs(s) {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Opaque != "" {
		return errors.New("a source must be an https URL or an absolute path")
	}
	switch {
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return errors.New("a source URL must not hold credentials, a query or a fragment")
	case u.Scheme == "s3":
		return errors.New("s3 sources are not supported yet; use https or a directory")
	case u.Scheme == "http" && !loopback(u):
		return errors.New("plain http is allowed only for this machine; use https")
	case u.Scheme != "https" && u.Scheme != "http":
		return errors.New("a source must be an https URL or an absolute path")
	}
	return nil
}

func loopback(u *url.URL) bool {
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

// Open returns a reader of the source at a URL or path that CheckURL accepts.
func Open(s string) (dataset.Fetcher, error) {
	if err := CheckURL(s); err != nil {
		return nil, err
	}
	if filepath.IsAbs(s) {
		return marked{dataset.Dir(s)}, nil
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	return marked{dataset.HTTP{Base: s, Client: &http.Client{
		Transport: t,
		Timeout:   15 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// The signature protects the content; this protects who sees the request.
			if req.URL.Scheme != "https" && !(loopback(req.URL) && loopback(via[0].URL)) {
				return errors.New("refused a redirect to plain http")
			}
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}}}, nil
}

// marked wraps every failure to read in ErrUnreachable, to tell it from a file
// that arrived and was wrong.
type marked struct{ from dataset.Fetcher }

func (m marked) Fetch(ctx context.Context, path string) (io.ReadCloser, error) {
	body, err := m.from.Fetch(ctx, path)
	if err != nil {
		return nil, unreachable(err)
	}
	return markedBody{body}, nil
}

type markedBody struct{ io.ReadCloser }

func (b markedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		err = unreachable(err)
	}
	return n, err
}

func unreachable(err error) error {
	return fmt.Errorf("%w: %w", ErrUnreachable, trimmed{err})
}

// trimmed drops the package's prefix from a message, since ours precedes it.
type trimmed struct{ error }

func (t trimmed) Error() string { return strings.TrimPrefix(t.error.Error(), "dataset: ") }
func (t trimmed) Unwrap() error { return t.error }
