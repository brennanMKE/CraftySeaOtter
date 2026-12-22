package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// applePlatforms maps Apple's platform names to availability keys. Platforms
// not named here are left out of cards.
var applePlatforms = map[string]string{
	"iOS": "ios", "iPadOS": "ipados", "Mac Catalyst": "maccatalyst", "macOS": "macos",
	"tvOS": "tvos", "visionOS": "visionos", "watchOS": "watchos",
}

// appleTools maps the names that testing frameworks have instead of platforms.
// They ship with Xcode, so its version is what a program needs.
var appleTools = map[string]string{"xcode": "xcode", "swift": "swift"}

var swiftModuleRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// AppleCards builds a card for every entry of the seed list. Availability and
// deprecation come from Apple's documentation index. The SDKs confirm that each
// framework or type exists on the platforms the index names; a difference is
// reported, and an entry no SDK has is refused.
//
// An index version that is too early would send an agent to an API that isn't
// there. So if every declaration in a framework is annotated in the SDK with a
// later version than the index gives, the card has the SDK's earliest one. If
// some declarations have no annotation, the index's version stays and the
// difference is reported. A version that is too late does no harm and stays.
//
// An entry is a framework (cryptokit) or something inside one
// (foundation/calendar/recurrencerule). The id grammar allows no further slash,
// so the second becomes platform:apple/foundation.calendar.recurrencerule.
func AppleCards(ctx context.Context, docs *AppleDocs, sdks SDKs, seed *Seed) ([]*card.Card, []Issue, error) {
	if seed.Vendor != "apple" {
		return nil, nil, errors.New("builtin: the seed list is not for apple")
	}
	if len(sdks) == 0 {
		return nil, nil, errors.New("builtin: no SDK to check against")
	}
	var cards []*card.Card
	var issues []Issue
	for _, e := range seed.Entries() {
		id := "platform:apple/" + strings.ReplaceAll(e.Name, "/", ".")
		build := appleCard
		if e.SDKModule != "" {
			build = sdkCard
		}
		c, found, err := build(ctx, docs, sdks, e, id)
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		issues = append(issues, found...)
		if err != nil {
			issues = append(issues, Issue{Refused, id, err.Error()})
			continue
		}
		cards = append(cards, c)
	}
	sortIssues(issues)
	return cards, issues, nil
}

func appleCard(ctx context.Context, docs *AppleDocs, sdks SDKs, e Entry, id string) (*card.Card, []Issue, error) {
	b, err := docs.get(ctx, e.Name)
	if err != nil {
		return nil, nil, err
	}
	var page applePage
	if err := json.Unmarshal(b, &page); err != nil {
		return nil, nil, err
	}
	module := page.module()
	if !swiftModuleRE.MatchString(module) {
		return nil, nil, errors.New("the index names no module to import")
	}
	sum, err := summary(e, page.plain(page.Abstract))
	if err != nil {
		return nil, nil, err
	}

	var issues []Issue
	mismatch := func(format string, args ...any) {
		issues = append(issues, Issue{Mismatch, id, fmt.Sprintf(format, args...)})
	}
	avail := map[string]card.Availability{}
	deprecated := 0
	tool := false
	for _, p := range page.Metadata.Platforms {
		key := applePlatforms[p.Name]
		if k := appleTools[strings.ToLower(p.Name)]; k != "" {
			key, tool = k, true
		}
		if key == "ipados" && p.IntroducedAt == "" { // both use the iOS SDK
			for _, ios := range page.Metadata.Platforms {
				if ios.Name == "iOS" && ios.IntroducedAt != "" {
					p.IntroducedAt = ios.IntroducedAt
					mismatch("the index gives no version for iPadOS; the card has the one for iOS")
				}
			}
		}
		switch {
		case key == "" || p.Unavailable:
			continue
		case p.Beta:
			mismatch("the index marks %s as beta; left out", p.Name)
			continue
		case p.IntroducedAt == "":
			mismatch("the index gives no version for %s; left out", p.Name)
			continue
		}
		avail[key] = card.Availability{Introduced: p.IntroducedAt, Deprecated: p.DeprecatedAt, Obsoleted: p.ObsoletedAt}
		if p.Deprecated || p.DeprecatedAt != "" {
			deprecated++
		}
	}
	if len(avail) == 0 {
		return nil, issues, errors.New("the index names no released platform")
	}

	symbol := ""
	if !page.framework() {
		symbol = page.Metadata.Title[strings.LastIndex(page.Metadata.Title, ".")+1:]
	}
	var tags []string
	if tool {
		for _, key := range slices.Sorted(maps.Keys(sdks)) {
			if sdks[key].hasTool(module) {
				tags = append(tags, withIPad(key)...)
			}
		}
		if len(tags) == 0 {
			return nil, issues, errors.New("no installed platform has the testing framework")
		}
	} else {
		confirmed := false
		var check []string // platforms to compare versions for
		for _, key := range slices.Sorted(maps.Keys(sdks)) {
			has, err := sdks[key].has(module, symbol)
			if objc, ok := strings.CutPrefix(page.Metadata.ExternalID, "c:objc(cs)"); err == nil && !has && symbol != "" && ok {
				// Swift can import a class under another name: NSTask is Process.
				has, err = sdks[key].has(module, objc)
			}
			if err != nil {
				return nil, issues, err
			}
			_, documented := avail[key]
			switch {
			case documented && has:
				confirmed = true
				check = append(check, key)
			case documented:
				mismatch("the index says %s has it; the SDK doesn't", key)
			case has:
				mismatch("the %s SDK has it; the index doesn't say so", key)
			}
		}
		if !confirmed {
			return nil, issues, errors.New("no installed SDK confirms it on a platform the index names")
		}
		symbols, err := readSymbols(ctx, sdks, check, module)
		if err != nil {
			return nil, issues, err
		}
		for _, key := range check {
			first, annotated, open := earliest(symbols[key])
			if symbol != "" {
				first, annotated, open = "", 0, 0
				for _, y := range symbols[key] {
					if y.Path == page.Metadata.Title {
						first = y.Introduced
					}
				}
			}
			for _, k := range withIPad(key) {
				a, documented := avail[k]
				if first == "" || !documented || !laterVersion(first, a.Introduced) {
					continue
				}
				switch {
				case open == 0:
					issues = append(issues, Issue{Corrected, id, fmt.Sprintf("%s %s in the index is now %s, from the SDK", k, a.Introduced, first)})
					a.Introduced = first
					avail[k] = a
				case annotated > open:
					mismatch("the index says %s %s; the SDK's earliest annotation is %s, but %d declarations have none", k, a.Introduced, first, open)
				}
			}
		}
		for _, key := range slices.Sorted(maps.Keys(avail)) {
			if key != "maccatalyst" { // a way to build for macOS, not a platform to target
				tags = append(tags, key)
			}
		}
	}
	status := card.StatusActive
	if deprecated == len(avail) {
		status = card.StatusDeprecated
	}
	return &card.Card{
		Schema:       card.SchemaVersion,
		Kind:         card.KindPlatform,
		PackageID:    id,
		Name:         page.Metadata.Title,
		Summary:      sum,
		Vendor:       "apple",
		DocsURL:      appleDocs + e.Name,
		Tags:         &card.Tags{Lang: []string{"swift"}, Platform: tags},
		Keywords:     e.Keywords,
		Use:          []card.Use{{Lang: "swift", Import: "import " + module}},
		Availability: avail,
		SourceIndex:  &card.SourceIndex{Name: "apple-docs"},
		Guidance:     e.Guidance.card(),
		Status:       status,
	}, issues, nil
}

// withIPad adds iPadOS, which has no SDK of its own, to iOS.
func withIPad(key string) []string {
	if key == "ios" {
		return []string{"ios", "ipados"}
	}
	return []string{key}
}

// readSymbols reads a module's symbols for several platforms at once.
func readSymbols(ctx context.Context, sdks SDKs, keys []string, module string) (map[string][]Symbol, error) {
	lists, errs := make([][]Symbol, len(keys)), make([]error, len(keys))
	var wg sync.WaitGroup
	for i, key := range keys {
		wg.Go(func() { lists[i], errs[i] = sdks[key].Symbols(ctx, module) })
	}
	wg.Wait()
	m := map[string][]Symbol{}
	for i, key := range keys {
		m[key] = lists[i]
	}
	return m, errors.Join(errs...)
}

// sdkCard builds the card of a C library that the documentation index lacks.
// The SDKs with its module map are its platforms. A platform has a version only
// if the SDK annotates most of the library's functions; the version is then the
// earliest one.
func sdkCard(ctx context.Context, _ *AppleDocs, sdks SDKs, e Entry, id string) (*card.Card, []Issue, error) {
	var issues []Issue
	var keys, tags []string
	use := card.Use{Lang: "swift", Import: "import " + e.SDKModule}
	for _, key := range slices.Sorted(maps.Keys(sdks)) {
		found, link, err := sdks[key].library(e.SDKModule)
		if err != nil {
			return nil, nil, err
		}
		if found {
			keys = append(keys, key)
			tags = append(tags, withIPad(key)...)
			use.Link = link
		}
	}
	if len(keys) == 0 {
		return nil, nil, fmt.Errorf("no installed SDK has a module map for %s", e.SDKModule)
	}
	symbols, err := readSymbols(ctx, sdks, keys, e.SDKModule)
	if err != nil {
		return nil, nil, err
	}
	avail := map[string]card.Availability{}
	for _, key := range keys {
		first, annotated, open := earliest(symbols[key], "func")
		if annotated <= open {
			issues = append(issues, Issue{Unindexed, id, fmt.Sprintf("the %s SDK has it but gives no version", key)})
			continue
		}
		for _, k := range withIPad(key) {
			avail[k] = card.Availability{Introduced: first}
		}
	}
	return &card.Card{
		Schema:       card.SchemaVersion,
		Kind:         card.KindPlatform,
		PackageID:    id,
		Name:         e.SDKModule,
		Summary:      e.Summary,
		Vendor:       "apple",
		Tags:         &card.Tags{Lang: []string{"swift"}, Platform: tags},
		Keywords:     e.Keywords,
		Use:          []card.Use{use},
		Availability: avail,
		SourceIndex:  &card.SourceIndex{Name: "apple-sdk"},
		Guidance:     e.Guidance.card(),
		Status:       card.StatusActive,
	}, issues, nil
}
