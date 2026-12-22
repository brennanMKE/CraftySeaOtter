// Package htmltemplate_test checks the guidance for html/template.
package htmltemplate_test

import (
	"bytes"
	"errors"
	"html"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func render(t *testing.T, text string, data any) string {
	t.Helper()
	var b bytes.Buffer
	if err := template.Must(template.New("").Parse(text)).Execute(&b, data); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestFrameworkAttributes(t *testing.T) {
	const attack = `');alert(1);('`
	// What a script library sees after the browser has decoded the attribute.
	for _, attr := range []string{"@click", "x-on:click", "x-data", "hx-vals"} {
		got := html.UnescapeString(render(t, `<a `+attr+`="open('{{.}}')">`, attack))
		if !strings.Contains(got, "open('');alert(1);('')") {
			t.Errorf("%s: %s; the card says the value isn't escaped for script", attr, got)
		}
	}
	got := html.UnescapeString(render(t, `<a onclick="open('{{.}}')">`, attack))
	if strings.Contains(got, "');alert") {
		t.Errorf("onclick: %s", got)
	}
	if got := render(t, `<a data-name="{{.}}" @click="open($el.dataset.name)">`, attack); strings.Contains(got, `"open('`) || !strings.Contains(got, `data-name="&#39;);alert(1);(&#39;"`) {
		t.Errorf("data attribute: %s", got)
	}
}

func TestFrameworkURLs(t *testing.T) {
	const v = "a&admin=1"
	if got := html.UnescapeString(render(t, `<a hx-get="/find?q={{.}}">`, v)); got != `<a hx-get="/find?q=a&admin=1">` {
		t.Errorf("hx-get: %s", got)
	}
	for _, text := range []string{`<a href="/find?q={{.}}">`, `<a hx-get="/find?q={{urlquery .}}">`} {
		if got := html.UnescapeString(render(t, text, v)); !strings.Contains(got, "q=a%26admin%3d1") && !strings.Contains(got, "q=a%26admin%3D1") {
			t.Errorf("%s: %s", text, got)
		}
	}
}

func TestSchemes(t *testing.T) {
	for _, u := range []string{"tel:+15550100", "sms:+15550100", "myapp://open"} {
		if got := render(t, `<a href="{{.}}">`, u); got != `<a href="#ZgotmplZ">` {
			t.Errorf("%s: %s", u, got)
		}
		if got := render(t, `<a href="{{.}}">`, template.URL(u)); strings.Contains(got, "Zgotmpl") {
			t.Errorf("template.URL(%s): %s", u, got)
		}
	}
	if got := render(t, `<a href="tel:{{.}}">`, "+15550100"); strings.Contains(got, "Zgotmpl") {
		t.Errorf("scheme in the template: %s", got)
	}
	if got := render(t, `<a href="{{.}}">`, "mailto:a@example.com"); strings.Contains(got, "Zgotmpl") {
		t.Errorf("mailto: %s", got)
	}
}

type page struct{}

func (page) Name() (string, error) { return "", errors.New("database is gone") }

func TestExecuteErrorAfterOutput(t *testing.T) {
	tmpl := template.Must(template.New("").Parse(`<p>start</p>{{.Name}}`))
	w := httptest.NewRecorder()
	if err := tmpl.Execute(w, page{}); err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
	}
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "<p>start</p>") {
		t.Errorf("direct: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	var b bytes.Buffer
	if err := tmpl.Execute(&b, page{}); err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
	}
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "start") {
		t.Errorf("buffered: %d %s", w.Code, w.Body)
	}
}
