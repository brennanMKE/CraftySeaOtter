//go:build go1.27

// Package jsonv2_test checks the guidance for encoding/json/v2 and what the
// encoding/json card says about it.
package jsonv2_test

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"strings"
	"testing"
	"time"
)

func encode(t *testing.T, v any, opts ...json.Options) string {
	t.Helper()
	b, err := json.Marshal(v, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNamesAreCaseSensitive(t *testing.T) {
	type untagged struct{ Name string }
	type tagged struct {
		Name string `json:"name"`
	}
	in := []byte(`{"name":"otto"}`)
	var a, c untagged
	var b tagged
	if err := json.Unmarshal(in, &a); err != nil || a.Name != "" {
		t.Errorf("untagged: %+v, %v; the card says it stays empty without an error", a, err)
	}
	if err := json.Unmarshal(in, &b); err != nil || b.Name != "otto" {
		t.Errorf("tagged: %+v, %v", b, err)
	}
	if err := jsonv1.Unmarshal(in, &c); err != nil || c.Name != "otto" {
		t.Errorf("v1: %+v, %v", c, err)
	}
	if err := json.Unmarshal(in, &a, json.RejectUnknownMembers(true)); err == nil {
		t.Error("RejectUnknownMembers found nothing")
	}
}

func TestDuplicatesAreRefused(t *testing.T) {
	var v struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal([]byte(`{"role":"user","role":"admin"}`), &v); err == nil {
		t.Error("duplicate names were accepted")
	}
	v.Role = ""
	if err := json.Unmarshal([]byte(`{"role":"user","ROLE":"admin"}`), &v); err != nil || v.Role != "user" {
		t.Errorf("other case: %+v, %v", v, err)
	}
}

func TestNoHTMLEscaping(t *testing.T) {
	const s = "</script>&<script>"
	if got := encode(t, s); got != `"</script>&<script>"` {
		t.Errorf("v2 default: %s", got)
	}
	if got := encode(t, s, jsontext.EscapeForHTML(true)); strings.ContainsAny(got, "<>&") {
		t.Errorf("EscapeForHTML: %s", got)
	}
	if got, _ := jsonv1.Marshal(s); strings.ContainsAny(string(got), "<>&") {
		t.Errorf("v1: %s", got)
	}
}

func TestMapOrder(t *testing.T) {
	m := map[int]int{}
	for i := range 50 {
		m[i] = i
	}
	seen, sorted := map[string]bool{}, map[string]bool{}
	for range 20 {
		seen[encode(t, m)] = true
		sorted[encode(t, m, json.Deterministic(true))] = true
	}
	if len(seen) < 2 || len(sorted) != 1 {
		t.Errorf("%d encodings by default, %d with Deterministic", len(seen), len(sorted))
	}
}

func TestOmitEmptyKeepsZeroNumbers(t *testing.T) {
	type s struct {
		N int  `json:"n,omitempty"`
		B bool `json:"b,omitempty"`
	}
	type z struct {
		N int  `json:"n,omitzero"`
		B bool `json:"b,omitzero"`
	}
	if got := encode(t, s{}); got != `{"n":0,"b":false}` {
		t.Errorf("v2 omitempty: %s", got)
	}
	type empty struct {
		S string         `json:"s,omitempty"`
		A []int          `json:"a,omitempty"`
		M map[string]int `json:"m,omitempty"`
		P *int           `json:"p,omitempty"`
	}
	if got := encode(t, empty{A: []int{}, M: map[string]int{}}); got != `{}` {
		t.Errorf("v2 omitempty on empty values: %s", got)
	}
	if got := encode(t, z{}); got != `{}` {
		t.Errorf("v2 omitzero: %s", got)
	}
	if got, _ := jsonv1.Marshal(s{}); string(got) != `{}` {
		t.Errorf("v1 omitempty: %s", got)
	}
}

func TestNilSlice(t *testing.T) {
	if got := encode(t, []int(nil)); got != "[]" {
		t.Errorf("nil slice: %s", got)
	}
	if got := encode(t, []int(nil), json.FormatNilSliceAsNull(true)); got != "null" {
		t.Errorf("FormatNilSliceAsNull: %s", got)
	}
}

// UnmarshalRead wants the end of the input, which a stream that stays open
// doesn't reach.
func TestUnmarshalReadWaitsForEOF(t *testing.T) {
	var v map[string]int
	if err := json.UnmarshalRead(strings.NewReader(`{"a":1} {"a":2}`), &v); err == nil {
		t.Error("a second value was accepted")
	}
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		var v map[string]int
		done <- json.UnmarshalRead(r, &v)
	}()
	io.WriteString(w, `{"a":1}`+"\n")
	select {
	case err := <-done:
		t.Errorf("returned before the end of the input: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	w.Close()
	if err := <-done; err != nil {
		t.Error(err)
	}

	r, w = io.Pipe()
	go io.WriteString(w, `{"a":1}`+"\n")
	if err := json.UnmarshalDecode(jsontext.NewDecoder(r), &v); err != nil || v["a"] != 1 {
		t.Errorf("UnmarshalDecode: %v, %v", v, err)
	}
	r.Close()
}
