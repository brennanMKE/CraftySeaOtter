// Package url_test checks the guidance for net/url.
package url_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func parse(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestParseAcceptsAlmostAnything(t *testing.T) {
	for _, s := range []string{"example.com/a", "localhost:8080", "javascript:alert(1)", "not a url", ""} {
		u, err := url.Parse(s)
		if err != nil || u.Host != "" {
			t.Errorf("%q: %v, %v", s, u, err)
		}
	}
	if u := parse(t, "localhost:8080"); u.Scheme != "localhost" {
		t.Errorf("scheme %q", u.Scheme)
	}
	valid := func(s string) bool {
		u, err := url.Parse(s)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
	}
	if valid("example.com/a") || valid("localhost:8080") || valid("https://:80") || !valid("https://example.com") {
		t.Error("the scheme and host test is wrong")
	}
}

func local(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Host == "" && u.Scheme == "" &&
		strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.Contains(s, `\`)
}

// Browsers read a backslash as a slash, so both lead to evil.example.
func TestLocalRedirects(t *testing.T) {
	for _, s := range []string{`/\evil.example`, "///evil.example"} {
		if u := parse(t, s); u.Host != "" || u.IsAbs() {
			t.Errorf("%s: host %q", s, u.Host)
		}
		if local(s) {
			t.Errorf("%s counts as local", s)
		}
	}
	const s = `/\evil.example`
	w := httptest.NewRecorder()
	http.Redirect(w, httptest.NewRequest("GET", "/login", nil), s, http.StatusSeeOther)
	if got := w.Header().Get("Location"); got != s {
		t.Errorf("Location %s; Redirect used to send it unchanged", got)
	}
	if !local("/account?tab=1") {
		t.Error("a local path was refused")
	}
}

func TestJoinPath(t *testing.T) {
	base := parse(t, "https://api.example/v1/users")
	for in, want := range map[string]string{
		"../admin": "https://api.example/v1/admin",
		"a/b":      "https://api.example/v1/users/a/b",
		"a%2Fb":    "https://api.example/v1/users/a%2Fb",
		"50%":      "https://api.example/v1/users", // dropped without an error
	} {
		if got := base.JoinPath(in).String(); got != want {
			t.Errorf("JoinPath(%q) = %s, want %s", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"a/b":      "https://api.example/v1/users/a%2Fb",
		"50% off":  "https://api.example/v1/users/50%25%20off",
		"../admin": "https://api.example/v1/users/..%2Fadmin",
		"..":       "https://api.example/v1", // PathEscape leaves dots alone
	} {
		if got := base.JoinPath(url.PathEscape(in)).String(); got != want {
			t.Errorf("JoinPath(PathEscape(%q)) = %s, want %s", in, got, want)
		}
	}
	u := *base
	u.Path += "/" + url.PathEscape("a b")
	if got := u.String(); got != "https://api.example/v1/users/a%2520b" {
		t.Errorf("escaped text in Path: %s", got)
	}
}

func TestQueryDropsBadPairs(t *testing.T) {
	u := parse(t, "https://a.example/?q=100%&page=2&x=1;y=2")
	q := u.Query()
	if q.Has("q") || q.Has("x") || q.Get("page") != "2" {
		t.Errorf("Query: %v", q)
	}
	if _, err := url.ParseQuery(u.RawQuery); err == nil {
		t.Error("ParseQuery reported nothing")
	}
}
