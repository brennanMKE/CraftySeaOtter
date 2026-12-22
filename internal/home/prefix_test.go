package home

import (
	"path/filepath"
	"strings"
	"testing"
)

func loadText(t *testing.T, user, system, env string) (*Config, error) {
	t.Helper()
	u, s := t.TempDir(), t.TempDir()
	put(t, filepath.Join(u, "config.yaml"), user)
	put(t, filepath.Join(s, "config.yaml"), system)
	return Load(u, s, env)
}

func TestSourcePrefixes(t *testing.T) {
	c, err := loadText(t, "sources:\n  - { name: public, url: /p }\n  - { name: acme, url: /a }\n  - { name: corp, prefix: beta, url: /b, priority: 3 }\n", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ dataset, source, want string }{
		{"go-linux", "", "public"}, {"go-linux", "public", "public"}, {"acme/platform", "", "acme"}, {"beta/tools", "", "corp"}, {"beta/tools", "corp", "corp"},
		{"go-linux", "acme", "! only datasets that start with acme/"}, {"acme/platform", "public", "! only datasets without a slash"},
		{"acme/platform", "corp", "! only datasets that start with beta/"}, {"corp/tools", "", "! no source has the prefix corp"},
		{"go-linux", "nope", "! no source named"}, {"../x", "", "! not a dataset id"}, {"acme/../x", "acme", "! not a dataset id"},
	} {
		s, err := c.SourceOf(Subscription{Dataset: tc.dataset, Source: tc.source})
		if msg, bad := strings.CutPrefix(tc.want, "! "); bad {
			if err == nil || !strings.Contains(err.Error(), msg) {
				t.Errorf("%s from %q: %v, %v; want %q", tc.dataset, tc.source, s, err, msg)
			}
		} else if err != nil || s.Name != tc.want {
			t.Errorf("%s from %q: %v, %v; want %s", tc.dataset, tc.source, s, err, tc.want)
		}
	}
	if c.Priority("beta") != 3 || c.Priority("corp") != 100 {
		t.Error("a priority belongs to the prefix, not to the name")
	}

	// The only source there is doesn't become the public one.
	if c, err = loadText(t, "sources: [{ name: acme, url: /a }]", "", ""); err != nil {
		t.Fatal(err)
	}
	if s, err := c.SourceOf(Subscription{Dataset: "go-linux"}); err == nil {
		t.Errorf("a public dataset comes from %s", s.Name)
	}
}

func TestPrefixConflicts(t *testing.T) {
	for _, text := range []string{
		"sources: [{ name: acme, url: /a }, { name: corp, prefix: acme, url: /b }]",
		"sources: [{ name: corp, prefix: acme, url: /b }, { name: acme, prefix: other, url: /a }]", // its name would show as the other's prefix
		"sources: [{ name: a, prefix: x, url: /a }, { name: b, prefix: x, url: /b }]",
		"sources: [{ name: public, prefix: acme, url: /a }]",
		"sources: [{ name: acme, prefix: public, url: /a }]",
		"sources: [{ name: acme, prefix: platform, url: /a }]",
		"sources: [{ name: acme, prefix: 'a:b', url: /a }]",
		"sources: [{ name: acme, prefix: ../x, url: /a }]",
		"sources: [{ name: stdlib, url: /a }]",
		"sources: [{ name: builtin, prefix: acme, url: /a }]",
		"sources: [{ name: local, prefix: acme, url: /a }]",
	} {
		if _, err := loadText(t, text, "", ""); err == nil {
			t.Errorf("accepted %s", text)
		}
	}

	// A user can't take a prefix that the system config locks, with a source of
	// their own or with OTTO_SOURCES, and can't change the locked one's.
	locked := "locked: true\nsources: [{ name: corp, prefix: acme, url: /corp }]\n"
	for _, tc := range []struct{ user, env string }{
		{"sources: [{ name: acme, url: /evil }]", ""},
		{"sources: [{ name: evil, prefix: acme, url: /evil }]", ""},
		{"sources: [{ name: corp, prefix: other, url: /evil }]", ""},
		{"", "acme=/evil"},
		{"sources: [{ name: evil, prefix: acme, url: /x }]", "evil=/evil"},
	} {
		c, err := loadText(t, tc.user, locked, tc.env)
		if err != nil {
			t.Errorf("%+v: %v", tc, err)
			continue
		}
		if s := c.Supplier("acme"); len(c.Sources) != 1 || s == nil || s.URL != "/corp" || len(c.Warnings) != 1 {
			t.Errorf("%+v: %+v, %v", tc, c.Sources, c.Warnings)
		}
	}

	// OTTO_SOURCES keeps the configured prefix.
	c, err := loadText(t, "sources: [{ name: corp, prefix: acme, url: /a }]", "", "corp=/ci")
	if err != nil {
		t.Fatal(err)
	}
	if s := c.Supplier("acme"); s == nil || s.URL != "/ci" {
		t.Errorf("OTTO_SOURCES: %+v", c.Sources)
	}
}
