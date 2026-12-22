// Package oauth2_test checks the guidance for golang.org/x/oauth2 against servers
// on loopback.
package oauth2_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func tokenServer(t *testing.T, h func(url.Values) map[string]any) *oauth2.Config {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(h(r.PostForm))
	}))
	t.Cleanup(s.Close)
	return &oauth2.Config{ClientID: "id", ClientSecret: "secret", RedirectURL: "http://localhost/cb",
		Endpoint: oauth2.Endpoint{AuthURL: s.URL + "/auth", TokenURL: s.URL + "/token", AuthStyle: oauth2.AuthStyleInParams}}
}

// The client adds the token again on a redirect, where net/http drops it.
func TestTokenFollowsRedirects(t *testing.T) {
	got := make(chan string, 2)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get("Authorization")
	}))
	defer other.Close()
	elsewhere := strings.Replace(other.URL, "127.0.0.1", "localhost", 1) // another host
	api := httptest.NewServer(http.RedirectHandler(elsewhere, http.StatusFound))
	defer api.Close()

	plain, _ := http.NewRequest("GET", api.URL, nil)
	plain.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(plain)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if h := <-got; h != "" {
		t.Errorf("net/http sent %q", h)
	}

	c := oauth2.NewClient(context.Background(), oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "tok"}))
	if resp, err = c.Get(api.URL); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if h := <-got; h != "Bearer tok" {
		t.Errorf("oauth2 sent %q; the card says it sends the token", h)
	}

	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}
	if resp, err = c.Get(api.URL); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || len(got) != 0 {
		t.Errorf("status %d, %d requests", resp.StatusCode, len(got))
	}
}

// Refreshes use the context given to Client, not the request's.
func TestRefreshUsesClientContext(t *testing.T) {
	conf := tokenServer(t, func(url.Values) map[string]any {
		return map[string]any{"access_token": "new", "token_type": "Bearer", "expires_in": 3600}
	})
	api := httptest.NewServer(http.NotFoundHandler())
	defer api.Close()
	old := &oauth2.Token{AccessToken: "old", RefreshToken: "r", Expiry: time.Now().Add(-time.Hour)}

	ctx, cancel := context.WithCancel(context.Background())
	c := conf.Client(ctx, old)
	cancel() // as when the handler that made it returns
	if _, err := c.Get(api.URL); err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("error %v; the card says the refresh fails", err)
	}
	resp, err := conf.Client(context.WithoutCancel(ctx), old).Get(api.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

// A provider that rotates refresh tokens hands out a new one that only the token
// source knows.
func TestRotatedRefreshToken(t *testing.T) {
	n, live := 0, "r0"
	conf := tokenServer(t, func(f url.Values) map[string]any {
		if f.Get("refresh_token") != live {
			return map[string]any{"error": "invalid_grant"}
		}
		n++
		live = fmt.Sprint("r", n)
		return map[string]any{"access_token": "a", "refresh_token": live, "expires_in": 3600}
	})
	stored := &oauth2.Token{AccessToken: "old", RefreshToken: "r0", Expiry: time.Now().Add(-time.Hour)}
	tok, err := conf.TokenSource(context.Background(), stored).Token()
	if err != nil {
		t.Fatal(err)
	}
	if stored.RefreshToken != "r0" || tok.RefreshToken != "r1" {
		t.Errorf("stored %s, new %s", stored.RefreshToken, tok.RefreshToken)
	}
	if _, err := conf.TokenSource(context.Background(), stored).Token(); err == nil {
		t.Error("the old refresh token still works; the card says it fails")
	}
	if _, err := conf.TokenSource(context.Background(), &oauth2.Token{RefreshToken: tok.RefreshToken}).Token(); err != nil {
		t.Errorf("the saved token: %v", err)
	}
}

// PKCE needs an option on both calls; the challenge alone sends no verifier.
func TestPKCE(t *testing.T) {
	var form url.Values
	conf := tokenServer(t, func(f url.Values) map[string]any {
		form = f
		return map[string]any{"access_token": "a"}
	})
	v := oauth2.GenerateVerifier()
	u, _ := url.Parse(conf.AuthCodeURL("state", oauth2.S256ChallengeOption(v)))
	if u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("code_challenge") == v {
		t.Errorf("query %v", u.Query())
	}
	if _, err := conf.Exchange(context.Background(), "code"); err != nil || form.Has("code_verifier") {
		t.Errorf("form %v, %v", form, err)
	}
	if _, err := conf.Exchange(context.Background(), "code", oauth2.VerifierOption(v)); err != nil || form.Get("code_verifier") != v {
		t.Errorf("form %v, %v", form, err)
	}
}

// Exchange returns an ID token as it came, without checking it.
func TestIDTokenIsNotChecked(t *testing.T) {
	conf := tokenServer(t, func(url.Values) map[string]any {
		return map[string]any{"access_token": "a", "id_token": "not a token"}
	})
	tok, err := conf.Exchange(context.Background(), "code")
	if err != nil || tok.Extra("id_token") != "not a token" {
		t.Errorf("%v, %v; the card says it is passed on", tok, err)
	}
}
