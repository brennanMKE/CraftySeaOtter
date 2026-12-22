// Package oidc_test checks the guidance for github.com/coreos/go-oidc/v3 against
// a provider on loopback.
package oidc_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"golang.org/x/oauth2"
)

type idp struct {
	url string
	key *rsa.PrivateKey
}

func newIDP(t *testing.T, userinfo string) *idp {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	fake := &oidctest.Server{PublicKeys: []oidctest.PublicKey{{PublicKey: key.Public(), KeyID: "k", Algorithm: oidc.RS256}}}
	var base string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			rec := httptest.NewRecorder()
			fake.ServeHTTP(rec, r)
			var m map[string]any
			json.Unmarshal(rec.Body.Bytes(), &m)
			m["userinfo_endpoint"] = base + "/userinfo"
			json.NewEncoder(w).Encode(m)
		case "/userinfo":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, userinfo)
		default:
			fake.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(s.Close)
	base = s.URL
	fake.SetIssuer(s.URL)
	return &idp{url: s.URL, key: key}
}

func (p *idp) sign(claims map[string]any) string {
	all := map[string]any{"iss": p.url, "aud": "app", "sub": "u1", "exp": time.Now().Add(time.Hour).Unix()}
	for k, v := range claims {
		all[k] = v
	}
	b, _ := json.Marshal(all)
	return oidctest.SignIDToken(p.key, "k", oidc.RS256, string(b))
}

func provider(t *testing.T, p *idp) *oidc.Provider {
	t.Helper()
	pr, err := oidc.NewProvider(context.Background(), p.url)
	if err != nil {
		t.Fatal(err)
	}
	return pr
}

// Verify checks signature, issuer, audience and expiry, but returns the nonce
// unchecked.
func TestNonceIsNotChecked(t *testing.T) {
	p := newIDP(t, "")
	v := provider(t, p).Verifier(&oidc.Config{ClientID: "app"})
	tok, err := v.Verify(context.Background(), p.sign(map[string]any{"nonce": "somebody else's"}))
	if err != nil {
		t.Fatalf("%v; the card says it is accepted", err)
	}
	if tok.Nonce != "somebody else's" {
		t.Errorf("nonce %q", tok.Nonce)
	}
	for _, bad := range []map[string]any{{"aud": "other"}, {"iss": "https://example.com"}, {"exp": 1}} {
		if _, err := v.Verify(context.Background(), p.sign(bad)); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}

// An unverified address passes; the claim says so and nothing else does.
func TestUnverifiedEmail(t *testing.T) {
	p := newIDP(t, "")
	v := provider(t, p).Verifier(&oidc.Config{ClientID: "app"})
	tok, err := v.Verify(context.Background(), p.sign(map[string]any{"email": "ceo@example.com", "email_verified": false}))
	if err != nil {
		t.Fatalf("%v; the card says it is accepted", err)
	}
	var c struct {
		Email    string `json:"email"`
		Verified *bool  `json:"email_verified"`
	}
	if err := tok.Claims(&c); err != nil || c.Email != "ceo@example.com" || c.Verified == nil || *c.Verified {
		t.Errorf("claims %+v, %v", c, err)
	}
}

// UserInfo does not compare its subject with the ID token's.
func TestUserInfoSubject(t *testing.T) {
	p := newIDP(t, `{"sub":"u2","email":"two@example.com"}`)
	pr := provider(t, p)
	tok, err := pr.Verifier(&oidc.Config{ClientID: "app"}).Verify(context.Background(), p.sign(nil))
	if err != nil {
		t.Fatal(err)
	}
	ui, err := pr.UserInfo(context.Background(), oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "a"}))
	if err != nil {
		t.Fatalf("%v; the card says it is accepted", err)
	}
	if ui.Subject == tok.Subject {
		t.Error("the subjects should differ here")
	}
}

// A provider made with a short-lived context keeps working after it ends.
func TestCancelledSetupContext(t *testing.T) {
	p := newIDP(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	pr, err := oidc.NewProvider(ctx, p.url)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := pr.Verifier(&oidc.Config{ClientID: "app"}).Verify(context.Background(), p.sign(nil)); err != nil {
		t.Error(err)
	}
}
