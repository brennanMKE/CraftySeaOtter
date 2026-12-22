package home

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/dataset"
)

func TestUnsignedIsAnExplicitChoice(t *testing.T) {
	for _, text := range []string{
		"sources: [{ name: public, url: /p, unsigned: true }]",
		"sources: [{ name: acme, url: /p, unsigned: sometimes }]",
	} {
		if _, err := loadText(t, text, "", ""); err == nil {
			t.Errorf("accepted %s", text)
		}
	}
	dir, system := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, "config.yaml"), "sources: [{ name: acme, url: /a }, { name: corp, prefix: beta, url: /b, unsigned: true, git_hosts: [git.beta.example] }]")
	c, err := Load(dir, system, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Trust(c.Source("acme")); err == nil || !strings.Contains(err.Error(), "no key is trusted") {
		t.Errorf("a source without a key: %v", err)
	}
	if keys, err := c.Trust(c.Source("corp")); err != nil || len(keys) != 0 {
		t.Errorf("unsigned: %v, %v", keys, err)
	}
	pub, _, _ := ed25519.GenerateKey(nil)
	if _, err := TrustKeys(dir, "corp", []ed25519.PublicKey{pub}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Trust(c.Source("corp")); err == nil || !strings.Contains(err.Error(), "has a trusted key and also") {
		t.Errorf("a key and unsigned: %v", err)
	}

	// OTTO_SOURCES moves a source but can't make it unsigned, and a user can't make
	// a locked one unsigned.
	for _, tc := range []struct {
		user, system, env string
		want              bool
	}{
		{"sources: [{ name: acme, url: /a, unsigned: true }]", "", "acme=/ci", true},
		{"sources: [{ name: acme, url: /a }]", "", "acme=/ci", false},
		{"", "", "acme=/ci", false},
		{"sources: [{ name: acme, url: /a, unsigned: true }]", "locked: true\nsources: [{ name: acme, url: /s }]", "", false},
		{"sources: [{ name: acme, url: /a, unsigned: true }]", "locked: true\nsources: [{ name: acme, url: /s }]", "acme=/ci", false},
		{"sources: [{ name: acme, url: /a }]", "sources: [{ name: acme, url: /s, unsigned: true }]", "acme=/ci", false}, // the user's wins
	} {
		c, err := loadText(t, tc.user, tc.system, tc.env)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Source("acme").Unsigned; got != tc.want {
			t.Errorf("%+v: unsigned %v", tc, got)
		}
	}
}

func TestUnsignedNeedsTLS(t *testing.T) {
	for u, ok := range map[string]bool{"/dir": true, "https://git.example.com/x": true, "http://127.0.0.1:8080": false, "http://localhost": false, "http://git.example.com": false, "s3://b/x": false, "dir": false} {
		if _, err := OpenUnsigned(u); (err == nil) != ok {
			t.Errorf("%s: %v", u, err)
		}
	}
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer plain.Close()
	tls := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusFound))
	defer tls.Close()
	for _, unsigned := range []bool{false, true} {
		f, err := open(tls.URL, unsigned)
		if err != nil {
			t.Fatal(err)
		}
		f.(marked).from.(dataset.HTTP).Client.Transport = tls.Client().Transport
		_, err = f.Fetch(context.Background(), "x")
		if unsigned != (err != nil && strings.Contains(err.Error(), "plain http")) {
			t.Errorf("unsigned %v: %v", unsigned, err)
		}
	}
}

func TestUnsignedSerialDoesNotBindASigner(t *testing.T) {
	s, dir := &State{Datasets: map[string]map[string]Accepted{}}, t.TempDir()
	accept := func(serial int64, unsigned bool, want int64) {
		t.Helper()
		if err := s.Accept(dir, "acme", "acme/x", serial, unsigned, time.Now()); err != nil {
			t.Fatal(err)
		}
		if got := s.Datasets["acme"]["acme/x"]; got.Serial != want || got.Unsigned != unsigned {
			t.Errorf("%+v, want %d", got, want)
		}
	}
	accept(5, false, 5)
	if s.Floor("acme", "acme/x", true) != 5 {
		t.Error("an unsigned manifest may roll a signed one back")
	}
	accept(1<<60, true, 1<<60)
	accept(3, true, 1<<60)
	if got := s.Floor("acme", "acme/x", false); got != 5 {
		t.Errorf("the signer must reach %d, not its own last serial", got)
	}
	accept(6, false, 6)
	if got := s.Datasets["acme"]["acme/x"].SignedSerial; got != 0 {
		t.Errorf("kept %d", got)
	}
}
