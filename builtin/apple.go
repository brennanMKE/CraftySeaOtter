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

	"github.com/brennanMKE/CraftySeaOtter/card"
)

// applePlatforms maps Apple's platform names to availability keys. Platforms
// not named here are left out of cards.
var applePlatforms = map[string]string{
	"iOS": "ios", "iPadOS": "ipados", "Mac Catalyst": "maccatalyst", "macOS": "macos",
	"tvOS": "tvos", "visionOS": "visionos", "watchOS": "watchos",
}

var swiftModuleRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// AppleCards builds a card for every entry of the seed list. Availability and
// deprecation come from Apple's documentation index. The SDKs confirm that each
// framework or type exists on the platforms the index names; a difference is
// reported, and an entry no SDK has is refused.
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
		c, found, err := appleCard(ctx, docs, sdks, e, id)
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
	for _, p := range page.Metadata.Platforms {
		key := applePlatforms[p.Name]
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
	confirmed := false
	for _, key := range slices.Sorted(maps.Keys(sdks)) {
		has, err := sdks[key].has(module, symbol)
		if err != nil {
			return nil, issues, err
		}
		_, documented := avail[key]
		confirmed = confirmed || has && documented
		switch {
		case documented && !has:
			mismatch("the index says %s has it; the SDK doesn't", key)
		case has && !documented:
			mismatch("the %s SDK has it; the index doesn't say so", key)
		}
	}
	if !confirmed {
		return nil, issues, errors.New("no installed SDK confirms it on a platform the index names")
	}

	var tags []string
	for _, key := range slices.Sorted(maps.Keys(avail)) {
		if key != "maccatalyst" { // a way to build for macOS, not a platform to target
			tags = append(tags, key)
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
