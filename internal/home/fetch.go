package home

import (
	"context"
	"crypto/tls"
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
func Open(s string) (dataset.Fetcher, error) { return open(s, false) }

// OpenUnsigned is Open for a source without a key. Only TLS then protects what
// arrives, so plain http is refused also for this machine, and in redirects.
func OpenUnsigned(s string) (dataset.Fetcher, error) {
	if err := CheckUnsignedURL(s); err != nil {
		return nil, err
	}
	return open(s, true)
}

// CheckUnsignedURL is CheckURL for a source without a key.
func CheckUnsignedURL(s string) error {
	if err := CheckURL(s); err != nil {
		return err
	}
	if u, err := url.Parse(s); !filepath.IsAbs(s) && (err != nil || u.Scheme != "https") {
		return errors.New("an unsigned source must be an https URL or an absolute path")
	}
	return nil
}

func open(s string, unsigned bool) (dataset.Fetcher, error) {
	if err := CheckURL(s); err != nil {
		return nil, err
	}
	if filepath.IsAbs(s) {
		return marked{dataset.Dir(s), trimmed}, nil
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	return marked{from: dataset.HTTP{Base: s, Client: &http.Client{
		Transport: t,
		Timeout:   15 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// The signature, if there is one, protects the content; this protects who
			// sees the request.
			if req.URL.Scheme != "https" && (unsigned || !(loopback(req.URL) && loopback(via[0].URL))) {
				return errPlainRedirect
			}
			if len(via) > 5 {
				return errManyRedirects
			}
			return nil
		},
	}}, message: httpMessage}, nil
}

var (
	errPlainRedirect = errors.New("refused a redirect to plain http")
	errManyRedirects = errors.New("too many redirects")
)

// marked wraps every failure to read in ErrUnreachable, to tell it from a file
// that arrived and was wrong. message says what failed.
type marked struct {
	from    dataset.Fetcher
	message func(error) string
}

func (m marked) Fetch(ctx context.Context, path string) (io.ReadCloser, error) {
	body, err := m.from.Fetch(ctx, path)
	if err != nil {
		return nil, m.unreachable(err)
	}
	return markedBody{body, m}, nil
}

type markedBody struct {
	io.ReadCloser
	m marked
}

func (b markedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		err = b.m.unreachable(readError{err})
	}
	return n, err
}

func (m marked) unreachable(err error) error {
	return fmt.Errorf("%w: %w", ErrUnreachable, described{err, m.message(err)})
}

// described is an error with another message.
type described struct {
	error
	message string
}

func (d described) Error() string { return d.message }
func (d described) Unwrap() error { return d.error }

// readError is a failure in the middle of a file.
type readError struct{ error }

func (r readError) Unwrap() error { return r.error }

// trimmed drops the package's prefix from a message, since ours precedes it.
func trimmed(err error) string { return strings.TrimPrefix(err.Error(), "dataset: ") }

// httpMessage describes a failed request in our own words. The errors of net/http
// quote the server: a bad status line, a header, the address of a redirect. No
// signature covers those, and the message ends up in an agent's context.
func httpMessage(err error) string {
	var request *url.Error
	var read readError
	if !errors.As(err, &request) && !errors.As(err, &read) {
		return trimmed(err) // made by package dataset, such as an HTTP status
	}
	var network net.Error
	var dns *net.DNSError
	var op *net.OpError
	var cert *tls.CertificateVerificationError
	switch {
	case errors.Is(err, errPlainRedirect):
		return errPlainRedirect.Error()
	case errors.Is(err, errManyRedirects):
		return errManyRedirects.Error()
	case errors.Is(err, context.Canceled):
		return "interrupted"
	case errors.As(err, &network) && network.Timeout():
		return "it did not answer in time"
	case errors.As(err, &dns):
		return "its host name can't be resolved"
	case errors.As(err, &cert):
		return "its TLS certificate is not valid"
	case errors.As(err, &op) && op.Op == "dial":
		return "it can't be connected to"
	case errors.As(err, &op), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "the connection broke"
	}
	return "its answer is not valid HTTP"
}
