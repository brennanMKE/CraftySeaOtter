// Package ingest builds package cards from what a forge reports about a repo.
// It is the only writer of a card's release facts (docs/registry-spec.md
// sections 3, 6.3 and 8.6).
//
// [Forge] is the source of facts and [GitHub] its implementation. [Builder] is
// deterministic: the same answers from the forge give the same card, byte for
// byte. No language model is involved anywhere.
//
// # Which release a card describes
//
//   - Drafts and pre-releases are ignored. A tag with a semver pre-release
//     suffix, such as v2.0.0-rc.1, counts as a pre-release whatever the forge
//     says.
//   - Tags of Go submodules, such as exp/v0.3.0, are ignored. They version
//     another module in the same repo, not the one at its root.
//   - Of what is left the highest version wins, not the newest date, so a late
//     fix to an old version doesn't replace a newer one. Tags that are not
//     versions count only if the repo has no others; then the newest date wins.
//   - A repo that has published no release at all is described by its highest
//     stable version tag, as many Go projects only tag. Such a card has no notes
//     URL, and its date is the annotated tag's or the commit's.
//   - A repo whose releases are all ruled out above, or that has neither releases
//     nor version tags, is refused with [ErrNoRelease].
//   - A stable tag newer than the latest release gives a warning, not a card.
//
// A release whose tag moved to another commit after the card recorded it is
// never adopted: [Builder.Refresh] returns a [RetaggedError].
//
// Everything a repo says about itself is untrusted: its description, its
// .otto/guidance.yaml and its go.mod. Text that fails the checks of spec section
// 6.8 is left out of the card and named in [Result.Warnings].
package ingest
