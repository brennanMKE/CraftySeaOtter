package builtin

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

const (
	cryptoPage = `{"abstract":[{"type":"text","text":"Perform "},{"type":"codeVoice","code":"crypto"},{"type":"text","text":" with "},
		{"type":"reference","identifier":"doc://x"},{"type":"emphasis","inlineContent":[{"type":"text","text":"."}]}],
		"references":{"doc://x":{"title":"Keys"}},
		"metadata":{"title":"Apple CryptoKit","externalID":"CryptoKit","symbolKind":"module","platforms":[
		{"name":"iOS","introducedAt":"13.0"},{"name":"macOS","introducedAt":"10.15"},{"name":"Mac Catalyst","introducedAt":"15.0"},
		{"name":"visionOS","introducedAt":"30.0","beta":true},{"name":"tvOS"},{"name":"watchOS","unavailable":true},{"name":"toasterOS","introducedAt":"1.0"}]}}`
	rulePage = `{"abstract":[{"type":"text","text":"A rule."}],"metadata":{"title":"Calendar.RecurrenceRule","externalID":"s:x","symbolKind":"struct",
		"modules":[{"name":"Foundation"}],"platforms":[{"name":"macOS","introducedAt":"15.0"},{"name":"iOS","introducedAt":"18.0"}]}}`
	xmlPage = `{"abstract":[{"type":"text","text":"A parser."}],"metadata":{"title":"XMLParser","symbolKind":"class",
		"modules":[{"name":"Foundation"}],"platforms":[{"name":"macOS","introducedAt":"10.0","deprecatedAt":"26.0"}]}}`
	ghostPage = `{"abstract":[{"type":"text","text":"Boo."}],"metadata":{"title":"Ghost","externalID":"Ghost","symbolKind":"module",
		"platforms":[{"name":"macOS","introducedAt":"10.0"}]}}`
	barePage = `{"abstract":[{"type":"text","text":"Bare."}],"metadata":{"title":"Bare","externalID":"Bare","symbolKind":"module"}}`
)

func TestAppleCards(t *testing.T) {
	cache, mac, ios := t.TempDir(), t.TempDir(), t.TempDir()
	writeFiles(t, cache, map[string]string{
		"cryptokit.json": cryptoPage, "foundation.calendar.recurrencerule.json": rulePage,
		"foundation.xmlparser.json": xmlPage, "ghost.json": ghostPage, "bare.json": barePage, "nothere.missing": "",
	})
	const fw = "System/Library/Frameworks/"
	writeFiles(t, mac, map[string]string{
		fw + "CryptoKit.framework/Modules/CryptoKit.swiftmodule/a.swiftinterface":   "public struct SHA256 {}",
		fw + "Foundation.framework/Modules/Foundation.swiftmodule/a.swiftinterface": "extension Calendar {\n  public struct RecurrenceRule : Sendable {\n",
		fw + "Foundation.framework/Headers/NSXMLParser.h":                           "@interface NSXMLParser : NSObject",
		fw + "Ghost.framework/Ghost.tbd":                                            "",
	})
	writeFiles(t, ios, map[string]string{
		fw + "Foundation.framework/Headers/NSXMLParser.h": "@interface NSXMLParser : NSObject",
	})
	seed := mustSeed(t, `vendor: apple
modules:
  auth:
    - name: cryptokit
      keywords: [crypto]
    - name: foundation/calendar/recurrencerule
      keywords: [calendar]
    - name: foundation/xmlparser
      keywords: [xml]
    - name: ghost
      keywords: [ui]
    - name: bare
      keywords: [ui]
    - name: nothere
      keywords: [ui]
`)
	docs := &AppleDocs{Dir: cache, Offline: true}
	list, issues, err := AppleCards(context.Background(), docs, SDKs{"macos": SDK(mac), "ios": SDK(ios)}, seed)
	if err != nil {
		t.Fatal(err)
	}
	cards := byID(list)
	if len(cards) != 3 {
		t.Fatalf("cards: %v; issues: %v", slices.Collect(maps.Keys(cards)), issues)
	}

	c := cards["platform:apple/cryptokit"]
	if c.Summary != "Perform crypto with Keys." || c.Name != "Apple CryptoKit" || c.Use[0].Import != "import CryptoKit" ||
		c.DocsURL != "https://developer.apple.com/documentation/cryptokit" || !slices.Equal(c.Tags.Platform, []string{"ios", "macos"}) {
		t.Errorf("cryptokit: %+v", c)
	}
	wantAvail := map[string]card.Availability{"ios": {Introduced: "13.0"}, "macos": {Introduced: "10.15"}, "maccatalyst": {Introduced: "15.0"}}
	if !maps.Equal(c.Availability, wantAvail) {
		t.Errorf("cryptokit availability: %v", c.Availability)
	}
	if r := cards["platform:apple/foundation.calendar.recurrencerule"]; r == nil || r.Use[0].Import != "import Foundation" {
		t.Errorf("recurrencerule: %+v", r)
	}
	if x := cards["platform:apple/foundation.xmlparser"]; x == nil || x.Status != card.StatusDeprecated || x.Availability["macos"].Deprecated != "26.0" {
		t.Errorf("xmlparser: %+v", x)
	}

	for _, want := range []Issue{
		{Mismatch, "platform:apple/cryptokit", "visionOS as beta"},
		{Mismatch, "platform:apple/cryptokit", "no version for tvOS"},
		{Mismatch, "platform:apple/cryptokit", "ios has it; the SDK doesn't"},
		{Mismatch, "platform:apple/foundation.calendar.recurrencerule", "ios has it; the SDK doesn't"},
		{Mismatch, "platform:apple/foundation.xmlparser", "the ios SDK has it"},
		{Mismatch, "platform:apple/ghost", "macos has it; the SDK doesn't"},
		{Refused, "platform:apple/ghost", "no installed SDK"},
		{Refused, "platform:apple/bare", "no released platform"},
		{Refused, "platform:apple/nothere", "not in the index"},
	} {
		if !hasIssue(issues, want.Kind, want.ID, want.Message) {
			t.Errorf("missing: %v", want)
		}
	}
	if len(issues) != 9 {
		t.Errorf("issues: %v", issues)
	}

	// The whole run is repeatable, byte for byte.
	out := t.TempDir()
	if _, more, err := Write(out, list, day1); err != nil || len(more) > 0 {
		t.Fatal(err, more)
	}
	before := readTree(t, out)
	list, _, err = AppleCards(context.Background(), docs, SDKs{"macos": SDK(mac), "ios": SDK(ios)}, seed)
	if err != nil {
		t.Fatal(err)
	}
	if res, _, err := Write(out, list, day2); err != nil || res.Written != 0 || !maps.Equal(before, readTree(t, out)) {
		t.Errorf("second run: %+v, %v", res, err)
	}
}

func TestAppleDocsFetch(t *testing.T) {
	var log []string
	busy := 2
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log = append(log, r.URL.Path)
		switch r.URL.Path {
		case "/a.json":
			w.Write([]byte(`{}`))
		case "/busy/x.json":
			if busy > 0 {
				busy--
				w.Header().Set("Retry-After", "20")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Write([]byte(`{}`))
		case "/html.json":
			w.Write([]byte(`<html>`))
		case "/no.json":
			w.WriteHeader(http.StatusForbidden)
		case "/down.json":
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	var slept []time.Duration
	d := &AppleDocs{Dir: t.TempDir(), Max: 13, base: srv.URL + "/", Sleep: func(d time.Duration) { slept = append(slept, d) }}
	ctx := context.Background()

	for range 2 { // the second round comes from the cache
		if b, err := d.get(ctx, "a"); err != nil || string(b) != "{}" {
			t.Fatal(string(b), err)
		}
		if _, err := d.get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	if len(log) != 2 {
		t.Errorf("requests: %v", log)
	}

	slept = nil
	if _, err := d.get(ctx, "busy/x"); err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{time.Second, 20 * time.Second, 40 * time.Second}; !slices.Equal(slept, want) {
		t.Errorf("waits: %v, want %v", slept, want)
	}
	for _, name := range []string{"html", "no"} { // refused at once
		n := len(log)
		if _, err := d.get(ctx, name); err == nil || len(log) != n+1 {
			t.Errorf("%s: %v after %d requests", name, err, len(log)-n)
		}
	}
	n := len(log)
	if _, err := d.get(ctx, "down"); err == nil || len(log) != n+4 {
		t.Errorf("down: %v after %d requests", err, len(log)-n)
	}

	d.Refresh = true
	if _, err := d.get(ctx, "a"); err != nil {
		t.Error(err)
	}
	if _, err := d.get(ctx, "a"); err != nil {
		t.Error(err)
	}
	if _, err := d.get(ctx, "a"); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("past the limit: %v", err)
	}
	if d.Requests() != 13 || len(log) != 13 {
		t.Errorf("sent %d, served %d", d.Requests(), len(log))
	}
	for _, name := range []string{"", "../x", "/a", "A", "a//b", "a?b"} {
		if _, err := d.get(ctx, name); err == nil || strings.Contains(err.Error(), "limit") {
			t.Errorf("%q: %v", name, err)
		}
	}
}
