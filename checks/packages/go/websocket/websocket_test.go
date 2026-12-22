// Package websocket_test checks the guidance for github.com/coder/websocket.
package websocket_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// serve accepts connections and hands each to f.
func serve(t *testing.T, o *websocket.AcceptOptions, f func(context.Context, *websocket.Conn)) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, o)
		if err != nil {
			return
		}
		defer c.CloseNow()
		f(r.Context(), c)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func dial(t *testing.T, url, origin string) (*websocket.Conn, error) {
	t.Helper()
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	c, _, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		t.Cleanup(func() { c.CloseNow() })
	}
	return c, err
}

func ctx(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return c
}

// Browsers on other sites are refused unless listed. A pattern without a scheme is
// a host, port included.
func TestOrigin(t *testing.T) {
	hold := func(c context.Context, ws *websocket.Conn) { ws.Read(c) }
	const site = "https://app.example.com"
	for name, c := range map[string]struct {
		o      *websocket.AcceptOptions
		origin string
		ok     bool
	}{
		"default, other site": {nil, site, false},
		"default, no Origin":  {nil, "", true},
		"host":                {&websocket.AcceptOptions{OriginPatterns: []string{"app.example.com"}}, site, true},
		"scheme and host":     {&websocket.AcceptOptions{OriginPatterns: []string{site}}, site, true},
		"trailing slash":      {&websocket.AcceptOptions{OriginPatterns: []string{site + "/"}}, site, false},
		"host without port":   {&websocket.AcceptOptions{OriginPatterns: []string{"localhost"}}, "http://localhost:5173", false},
		"host and any port":   {&websocket.AcceptOptions{OriginPatterns: []string{"localhost:*"}}, "http://localhost:5173", true},
		"loose suffix":        {&websocket.AcceptOptions{OriginPatterns: []string{"*example.com"}}, "https://evilexample.com", true},
		"strict suffix":       {&websocket.AcceptOptions{OriginPatterns: []string{"*.example.com"}}, "https://evilexample.com", false},
		"subdomain":           {&websocket.AcceptOptions{OriginPatterns: []string{"*.example.com"}}, site, true},
		"InsecureSkipVerify":  {&websocket.AcceptOptions{InsecureSkipVerify: true}, "https://evil.example", true},
	} {
		if _, err := dial(t, serve(t, c.o, hold), c.origin); (err == nil) != c.ok {
			t.Errorf("%s: %v; want accepted %v", name, err, c.ok)
		}
	}
}

// A message over 32 KiB closes the connection on the reading side.
func TestReadLimit(t *testing.T) {
	try := func(size int, limit int64) error {
		c, err := dial(t, serve(t, nil, func(c context.Context, ws *websocket.Conn) {
			ws.Write(c, websocket.MessageText, []byte(strings.Repeat("x", size)))
			ws.Read(c)
		}), "")
		if err != nil {
			t.Fatal(err)
		}
		if limit != 0 {
			c.SetReadLimit(limit)
		}
		_, _, err = c.Read(ctx(t, 5*time.Second))
		return err
	}
	if err := try(32768, 0); err != nil {
		t.Errorf("32768 bytes: %v", err)
	}
	if err := try(32769, 0); !errors.Is(err, websocket.ErrMessageTooBig) {
		t.Errorf("32769 bytes: %v", err)
	}
	if err := try(100000, 1<<20); err != nil {
		t.Errorf("with a limit of 1 MiB: %v", err)
	}
}

// A Read whose context ends closes the connection.
func TestReadTimeoutCloses(t *testing.T) {
	c, err := dial(t, serve(t, nil, func(c context.Context, ws *websocket.Conn) { ws.Read(c) }), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Read(ctx(t, 50*time.Millisecond)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("read: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for err = nil; err == nil && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		err = c.Write(ctx(t, time.Second), websocket.MessageText, []byte("still there?"))
	}
	if err == nil {
		t.Error("the connection still works; the card says it is closed")
	}
}

// Ping, and noticing that the peer left, need somebody reading.
func TestNeedsReader(t *testing.T) {
	url := serve(t, nil, func(c context.Context, ws *websocket.Conn) { ws.Read(c) })
	c, err := dial(t, url, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Ping(ctx(t, 200*time.Millisecond)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ping without a reader: %v; the card says it waits", err)
	}
	if c, err = dial(t, url, ""); err != nil {
		t.Fatal(err)
	}
	c.CloseRead(context.Background())
	if err := c.Ping(ctx(t, 5*time.Second)); err != nil {
		t.Errorf("ping with CloseRead: %v", err)
	}

	// The context of CloseRead ends when the peer closes.
	gone := make(chan bool, 1)
	c, err = dial(t, serve(t, nil, func(c context.Context, ws *websocket.Conn) {
		select {
		case <-ws.CloseRead(c).Done():
			gone <- true
		case <-time.After(5 * time.Second):
			gone <- false
		}
	}), "")
	if err != nil {
		t.Fatal(err)
	}
	c.Close(websocket.StatusNormalClosure, "")
	if !<-gone {
		t.Error("CloseRead's context did not end")
	}
}
