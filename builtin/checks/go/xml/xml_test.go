// Package xml_test checks the guidance for encoding/xml.
package xml_test

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"testing"
)

const item = `<item xmlns:atom="http://www.w3.org/2005/Atom" xmlns:media="http://search.yahoo.com/mrss/">
<title>Title</title><link>https://example.com/a</link>
<atom:link href="https://example.com/feed"/><media:title>Caption</media:title></item>`

func TestTagWithoutNamespaceMatchesEveryNamespace(t *testing.T) {
	var naive struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
	}
	if err := xml.Unmarshal([]byte(item), &naive); err != nil {
		t.Fatal(err)
	}
	if naive.Title != "Caption" || naive.Link != "" {
		t.Errorf("got %+v; the card says the later element replaces the plain one", naive)
	}

	type element struct {
		XMLName xml.Name
		Text    string `xml:",chardata"`
	}
	var v struct {
		Titles []element `xml:"title"`
		Links  []element `xml:"link"`
	}
	if err := xml.Unmarshal([]byte(item), &v); err != nil {
		t.Fatal(err)
	}
	plain := func(es []element) string {
		for _, e := range es {
			if e.XMLName.Space == "" {
				return e.Text
			}
		}
		return ""
	}
	if plain(v.Titles) != "Title" || plain(v.Links) != "https://example.com/a" {
		t.Errorf("filtered: %+v", v)
	}
	var media struct {
		Title string `xml:"http://search.yahoo.com/mrss/ title"`
	}
	if err := xml.Unmarshal([]byte(item), &media); err != nil || media.Title != "Caption" {
		t.Errorf("with a namespace: %+v, %v", media, err)
	}
}

func latin1(label string, in io.Reader) (io.Reader, error) {
	if !strings.EqualFold(label, "iso-8859-1") {
		return nil, fmt.Errorf("unknown charset %q", label)
	}
	b, err := io.ReadAll(in)
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return strings.NewReader(string(r)), err
}

func TestOtherCharsets(t *testing.T) {
	const doc = "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><p>caf\xe9</p>"
	var s string
	if err := xml.Unmarshal([]byte(doc), &s); err == nil {
		t.Error("decoded without a CharsetReader")
	}
	dec := xml.NewDecoder(strings.NewReader(doc))
	dec.CharsetReader = latin1
	if err := dec.Decode(&s); err != nil || s != "café" {
		t.Errorf("got %q, %v", s, err)
	}
}

func TestHTMLEntities(t *testing.T) {
	const doc = "<p>a&nbsp;b</p>"
	var s string
	if err := xml.Unmarshal([]byte(doc), &s); err == nil {
		t.Error("&nbsp; was accepted")
	}
	dec := xml.NewDecoder(strings.NewReader(doc))
	dec.Entity = xml.HTMLEntity
	if err := dec.Decode(&s); err != nil || s != "a\u00a0b" {
		t.Errorf("with HTMLEntity: %q, %v", s, err)
	}
	dec = xml.NewDecoder(strings.NewReader("<p>fish & chips</p>"))
	if err := dec.Decode(&s); err == nil {
		t.Error("a bare & was accepted")
	}
	dec = xml.NewDecoder(strings.NewReader("<p>fish & chips</p>"))
	dec.Strict = false
	if err := dec.Decode(&s); err != nil || s != "fish & chips" {
		t.Errorf("Strict = false: %q, %v", s, err)
	}
}
