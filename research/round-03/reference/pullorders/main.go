// Command pullorders saves all orders of the shop API as JSON Lines.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	tries   = 5
	maxPage = 256 << 20
)

type page struct {
	Orders *[]json.RawMessage `json:"orders"`
	Next   *string            `json:"next"`
}

// retryable is an error worth another try after the given wait.
type retryable struct {
	err  error
	wait time.Duration
}

func (r *retryable) Error() string { return r.err.Error() }

type client struct {
	http    *http.Client
	token   string
	origin  *url.URL
	timeout time.Duration
}

func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}

func retryAfter(v string) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(0, time.Until(t))
	}
	return time.Second
}

func (c *client) try(u *url.URL) (*page, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, errOtherServer) {
			return nil, err
		}
		return nil, &retryable{err, time.Second}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		err := fmt.Errorf("%s answered %s", u.Redacted(), resp.Status)
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			return nil, &retryable{err, retryAfter(resp.Header.Get("Retry-After"))}
		}
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, &retryable{fmt.Errorf("%s: %w", u.Redacted(), err), time.Second}
	}
	var p page
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("%s did not answer with the expected JSON: %w", u.Redacted(), err)
	}
	if p.Orders == nil {
		return nil, fmt.Errorf(`%s answered without "orders"`, u.Redacted())
	}
	return &p, nil
}

func (c *client) get(u *url.URL) (*page, error) {
	for n := 1; ; n++ {
		p, err := c.try(u)
		var r *retryable
		if err == nil || !errors.As(err, &r) {
			return p, err
		}
		if n == tries {
			return nil, fmt.Errorf("gave up after %d tries: %w", tries, r.err)
		}
		time.Sleep(r.wait)
	}
}

var errOtherServer = errors.New("the API sent us to another server; not going there with the token")

func (c *client) pull(w io.Writer) (int, error) {
	seen := map[string]bool{}
	visited := map[string]bool{}
	for u := c.origin; ; {
		if visited[u.String()] {
			return 0, fmt.Errorf("the pages go round in a circle at %s", u.Redacted())
		}
		visited[u.String()] = true
		p, err := c.get(u)
		if err != nil {
			return 0, err
		}
		for _, o := range *p.Orders {
			var k struct {
				ID json.RawMessage `json:"id"`
			}
			if err := json.Unmarshal(o, &k); err != nil {
				return 0, fmt.Errorf("unexpected order: %w", err)
			}
			if k.ID == nil {
				return 0, errors.New("an order has no id")
			}
			if seen[string(k.ID)] {
				continue
			}
			seen[string(k.ID)] = true
			var line bytes.Buffer
			if err := json.Compact(&line, o); err != nil {
				return 0, err
			}
			line.WriteByte('\n')
			if _, err := w.Write(line.Bytes()); err != nil {
				return 0, err
			}
		}
		if p.Next == nil || *p.Next == "" {
			return len(seen), nil
		}
		next, err := u.Parse(*p.Next)
		if err != nil {
			return 0, err
		}
		if !sameOrigin(next, c.origin) {
			return 0, errOtherServer
		}
		u = next
	}
}

func run() error {
	addr := flag.String("url", "", "address of the orders API")
	out := flag.String("out", "", "file to write")
	timeout := flag.Duration("timeout", 10*time.Second, "limit for one request")
	flag.Parse()
	if *addr == "" || *out == "" || flag.NArg() > 0 || *timeout <= 0 {
		return errors.New("usage: pullorders -url URL -out FILE [-timeout 10s]")
	}
	token := os.Getenv("ORDERS_TOKEN")
	if token == "" {
		return errors.New("ORDERS_TOKEN is not set")
	}
	u, err := url.Parse(*addr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%q is not a web address", *addr)
	}
	c := &client{token: token, origin: u, timeout: *timeout}
	c.http = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !sameOrigin(req.URL, u) {
			return errOtherServer
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}}
	tmp, err := os.CreateTemp(filepath.Dir(*out), ".pullorders-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w := bufio.NewWriter(tmp)
	n, err := c.pull(w)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(*out); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := errors.Join(w.Flush(), tmp.Chmod(mode), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), *out); err != nil {
		return err
	}
	fmt.Printf("%d orders\n", n)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pullorders:", err)
		os.Exit(1)
	}
}
