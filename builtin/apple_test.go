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
	toolPage = `{"abstract":[{"type":"text","text":"Test."}],"metadata":{"title":"Tool Kit","externalID":"ToolKit","symbolKind":"module",
		"platforms":[{"name":"Xcode","introducedAt":"16.0"},{"name":"Swift","introducedAt":"6.0"}]}}`
	webPage = `{"abstract":[{"type":"text","text":"Web."}],"metadata":{"title":"Web","externalID":"Web","symbolKind":"module","platforms":[
		{"name":"macOS","introducedAt":"10.2"},{"name":"iOS","introducedAt":"9.0"},{"name":"iPadOS"}]}}`
	processPage = `{"abstract":[{"type":"text","text":"A child."}],"metadata":{"title":"Process","externalID":"c:objc(cs)NSTask","symbolKind":"class",
		"modules":[{"name":"Foundation"}],"platforms":[{"name":"macOS","introducedAt":"10.0"}]}}`
	barePage = `{"abstract":[{"type":"text","text":"Bare."}],"metadata":{"title":"Bare","externalID":"Bare","symbolKind":"module"}}`
)

func TestAppleCards(t *testing.T) {
	cache, mac, ios := t.TempDir(), t.TempDir(), t.TempDir()
	writeFiles(t, cache, map[string]string{
		"cryptokit.json": cryptoPage, "foundation.calendar.recurrencerule.json": rulePage,
		"foundation.xmlparser.json": xmlPage, "foundation.process.json": processPage, "ghost.json": ghostPage, "bare.json": barePage, "nothere.missing": "",
	})
	const fw = "System/Library/Frameworks/"
	writeFiles(t, mac, map[string]string{
		fw + "CryptoKit.framework/Modules/CryptoKit.swiftmodule/a.swiftinterface":   "public struct SHA256 {}",
		fw + "Foundation.framework/Modules/Foundation.swiftmodule/a.swiftinterface": "extension Calendar {\n  public struct RecurrenceRule : Sendable {\n",
		fw + "Foundation.framework/Headers/NSXMLParser.h":                           "@interface NSXMLParser : NSObject",
		fw + "Foundation.framework/Headers/NSTask.h":                                "@interface NSTask : NSObject",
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
    - name: foundation/process
      keywords: [subprocess]
    - name: ghost
      keywords: [ui]
    - name: bare
      keywords: [ui]
    - name: nothere
      keywords: [ui]
`)
	docs := &AppleDocs{Dir: cache, Offline: true}
	sdks := SDKs{"macos": {Root: mac, Symbols: symbols(nil)}, "ios": {Root: ios, Symbols: symbols(nil)}}
	list, issues, err := AppleCards(context.Background(), docs, sdks, seed)
	if err != nil {
		t.Fatal(err)
	}
	cards := byID(list)
	if len(cards) != 4 {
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

	if p := cards["platform:apple/foundation.process"]; p == nil || p.Name != "Process" {
		t.Errorf("process, NSTask in the SDK's headers: %+v", p)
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
	list, _, err = AppleCards(context.Background(), docs, sdks, seed)
	if err != nil {
		t.Fatal(err)
	}
	if res, _, err := Write(out, list, day2); err != nil || res.Written != 0 || !maps.Equal(before, readTree(t, out)) {
		t.Errorf("second run: %+v, %v", res, err)
	}
}

// symbols fakes an SDK's annotations: module, then "path kind version" lines.
func symbols(modules map[string][]string) func(context.Context, string) ([]Symbol, error) {
	return func(_ context.Context, module string) ([]Symbol, error) {
		var list []Symbol
		for _, line := range modules[module] {
			f := strings.Fields(line + " -")
			list = append(list, Symbol{Path: f[0], Kind: f[1], Introduced: strings.Trim(f[2], "-")})
		}
		return list, nil
	}
}

func TestAppleVersionsFromSDK(t *testing.T) {
	const fw = "System/Library/Frameworks/"
	cache, mac, ios, dev := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	writeFiles(t, cache, map[string]string{"web.json": webPage, "cryptokit.json": cryptoPage, "toolkit.json": toolPage, "foundation.xmlparser.json": xmlPage})
	for _, root := range []string{mac, ios} {
		writeFiles(t, root, map[string]string{
			fw + "Web.framework/Modules/module.modulemap":       "",
			fw + "CryptoKit.framework/Modules/module.modulemap": "",
			fw + "Foundation.framework/Headers/NSXMLParser.h":   "@interface NSXMLParser : NSObject",
			"usr/include/Lib.modulemap":                         "module Other [system] {\n  link \"other\"\n}\nmodule Lib [system] {\n  module Sub {\n    export *\n  }\n  link \"lib1\"\n}\n",
		})
	}
	writeFiles(t, dev, map[string]string{"Library/Frameworks/ToolKit.framework/Modules/module.modulemap": ""})
	seed := mustSeed(t, `vendor: apple
modules:
  ui:
    - name: web
      keywords: [web-ui]
    - name: cryptokit
      keywords: [crypto]
    - name: toolkit
      keywords: [testing]
    - name: foundation/xmlparser
      keywords: [xml]
    - name: lib
      sdk_module: Lib
      summary: "A C library."
      keywords: [sql]
    - name: nolib
      sdk_module: NoLib
      summary: "Not there."
      keywords: [sql]
`)
	sdks := SDKs{
		"macos": {Root: mac, Symbols: symbols(map[string][]string{
			"Web":        {"View class 10.10", "Page struct 10.4", "Page.old func 10.0", "kName var"}, // all later than 10.2
			"CryptoKit":  {"Hash struct 11.0", "Key struct 12.0", "Open struct"},                      // one without a version
			"Foundation": {"XMLParser class 10.3", "Other class 10.1"},
			"Lib":        {"open func", "close func", "backup func 10.9"},
		})},
		"ios": {Root: ios, Developer: dev, Symbols: symbols(map[string][]string{
			"Web": {"View class 8.0"}, // earlier than the index: left alone
			"Lib": {"open func 3.0", "close func 4.0", "backup func", "kind var"},
		})},
	}
	list, issues, err := AppleCards(context.Background(), &AppleDocs{Dir: cache, Offline: true}, sdks, seed)
	if err != nil {
		t.Fatal(err)
	}
	cards := byID(list)
	for id, want := range map[string]map[string]string{
		"platform:apple/web":                  {"macos": "10.4", "ios": "9.0", "ipados": "9.0"},
		"platform:apple/cryptokit":            {"macos": "10.15", "ios": "13.0", "maccatalyst": "15.0"},
		"platform:apple/toolkit":              {"xcode": "16.0", "swift": "6.0"},
		"platform:apple/foundation.xmlparser": {"macos": "10.3"},
		"platform:apple/lib":                  {"ios": "3.0", "ipados": "3.0"},
	} {
		got := map[string]string{}
		if c := cards[id]; c != nil {
			for k, a := range c.Availability {
				got[k] = a.Introduced
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", id, got, want)
		}
	}
	if c := cards["platform:apple/toolkit"]; c != nil && !slices.Equal(c.Tags.Platform, []string{"ios", "ipados"}) {
		t.Errorf("toolkit platforms: %v", c.Tags.Platform)
	}
	if c := cards["platform:apple/lib"]; c != nil && (c.SourceIndex.Name != "apple-sdk" || c.Use[0].Link != "lib1" ||
		!slices.Equal(c.Tags.Platform, []string{"ios", "ipados", "macos"})) {
		t.Errorf("lib: %+v", c)
	}
	for _, want := range []Issue{
		{Corrected, "platform:apple/web", "macos 10.2 in the index is now 10.4"},
		{Corrected, "platform:apple/foundation.xmlparser", "now 10.3"},
		{Mismatch, "platform:apple/web", "the card has the one for iOS"},
		{Mismatch, "platform:apple/cryptokit", "earliest annotation is 11.0, but 1 declarations"},
		{Unindexed, "platform:apple/lib", "the macos SDK"},
		{Refused, "platform:apple/nolib", "no installed SDK"},
	} {
		if !hasIssue(issues, want.Kind, want.ID, want.Message) {
			t.Errorf("missing: %v in %v", want, issues)
		}
	}
	if _, more, err := Write(t.TempDir(), list, day1); err != nil || len(more) > 0 {
		t.Error(err, more)
	}
}

func TestParseSymbolGraph(t *testing.T) {
	got, err := parseSymbolGraph([]byte(`{"symbols":[
		{"kind":{"identifier":"swift.struct"},"pathComponents":["Calendar","Rule"],"availability":[
			{"domain":"iOS","introduced":{"major":18}},{"domain":"macOS","introduced":{"major":15,"minor":2}}]},
		{"kind":{"identifier":"swift.class"},"pathComponents":["Plain"]},
		{"kind":{"identifier":"swift.class"},"pathComponents":["PhoneOnly"],"availability":[{"domain":"macOS","isUnconditionallyUnavailable":true}]},
		{"kind":{"identifier":"swift.func"},"pathComponents":["gone()"],"availability":[{"isUnconditionallyUnavailable":true}]},
		{"kind":{"identifier":"swift.func"},"pathComponents":["old()"],"availability":[{"domain":"macOS","introduced":{"major":10}}]}]}`), "macOS")
	want := []Symbol{{"Calendar.Rule", "struct", "15.2"}, {"Plain", "class", ""}, {"old()", "func", "10.0"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
}

func TestLaterVersion(t *testing.T) {
	for _, v := range []struct {
		a, b string
		want bool
	}{{"10.15", "10.4", true}, {"10.4", "10.15", false}, {"17.0", "16.0", true}, {"2", "2.0", false}, {"2.0.1", "2", true}} {
		if got := laterVersion(v.a, v.b); got != v.want {
			t.Errorf("laterVersion(%s, %s) = %v", v.a, v.b, got)
		}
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
