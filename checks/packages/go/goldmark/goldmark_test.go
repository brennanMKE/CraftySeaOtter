// Package goldmark_test checks the guidance for github.com/yuin/goldmark/v2.
package goldmark_test

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer/html"
)

func render(t *testing.T, src string, po []parser.Option, ho []html.Option) string {
	t.Helper()
	b := []byte(src)
	var buf bytes.Buffer
	if err := html.New(ho...).Render(&buf, b, parser.New(po...).Parse(b)); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

const table = "| a |\n|---|\n| b |\n"

// An extension has a parser half and a renderer half; either alone shows nothing
// or fails.
func TestExtensionHalves(t *testing.T) {
	po := []parser.Option{parser.WithExtensions(extension.NewGFMParser())}
	ho := []html.Option{html.WithExtensions(extension.NewGFMHTMLRenderer())}
	if s := render(t, table, po, ho); !strings.Contains(s, "<table>") {
		t.Errorf("both: %q", s)
	}
	if s := render(t, table, nil, ho); strings.Contains(s, "<table>") {
		t.Errorf("renderer only: %q", s)
	}
	var buf bytes.Buffer
	src := []byte(table)
	err := html.New().Render(&buf, src, parser.New(po...).Parse(src))
	t.Logf("parser only: %q, %v", buf.String(), err)
	if err == nil && strings.Contains(buf.String(), "<table>") {
		t.Errorf("parser only: %q", buf.String())
	}
}

const attack = "<script>alert(1)</script>\n\n[a](javascript:alert(1)) <img src=x onerror=alert(1)>\n\n![p](https://tracker.example/p.png)\n"

// The default drops raw HTML and script links, and WithUnsafe keeps them.
func TestUnsafe(t *testing.T) {
	s := render(t, attack, nil, nil)
	for _, bad := range []string{"<script", "javascript:", "onerror"} {
		if strings.Contains(s, bad) {
			t.Errorf("default has %s: %q", bad, s)
		}
	}
	if !strings.Contains(s, `src="https://tracker.example/p.png"`) {
		t.Errorf("%q; the card says remote images stay", s)
	}
	s = render(t, attack, nil, []html.Option{html.WithUnsafe()})
	for _, bad := range []string{"<script", "javascript:", "onerror"} {
		if !strings.Contains(s, bad) {
			t.Errorf("WithUnsafe lacks %s: %q", bad, s)
		}
	}
}

// Attributes let the author style the page and choose ids, without WithUnsafe.
func TestAttributes(t *testing.T) {
	src := "# Hi {#login .btn style=\"position:fixed;inset:0\" onclick=\"alert(1)\"}\n"
	s := render(t, src, []parser.Option{parser.WithAttribute()}, nil)
	if !strings.Contains(s, "position:fixed") || !strings.Contains(s, `id="login"`) || strings.Contains(s, "onclick") {
		t.Errorf("%q; the card says style and id stay and onclick goes", s)
	}
	if s := render(t, src, nil, nil); strings.Contains(s, "style=\"") {
		t.Errorf("default: %q", s)
	}
}

// Version 2 has no goldmark.New or goldmark.Convert.
func TestNoRootAPI(t *testing.T) {
	out, err := exec.Command("go", "doc", "github.com/yuin/goldmark/v2").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(string(out), "func ") {
		t.Errorf("%s\nthe card says the root package has no functions", out)
	}
}
