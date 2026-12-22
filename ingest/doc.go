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
// Package managers such as Go and SwiftPM install from git tags and don't read
// releases. So if the root of the default branch has a go.mod or a Package.swift, the
// card describes the highest version tag that they can install:
//
//   - Only full, stable versions count, so not v2.0.0-rc.1, and not the tags of Go
//     submodules, such as exp/v0.3.0. A tag whose release is a draft or marked as a
//     pre-release is skipped.
//   - The tag's own root must have a manifest. For Go, the tag must be a Go version,
//     its major number must fit the module path, no retract directive in the go.mod of
//     the module's highest version may name it, and the module proxy must have it, at
//     the tag's commit.
//   - Date and notes come from the tag's release if it has one. Otherwise there is no
//     notes URL, and the date is the annotated tag's or the commit's.
//   - If no tag passes, the rule for other repos applies, with a warning. A release
//     that this rule refused then has no Go install command.
//
// In every other repo the card describes a release:
//
//   - Drafts, pre-releases, versions with a pre-release suffix, and tags of
//     submodules are ignored.
//   - Tags that are not versions count only if the repo has no others; then the
//     newest date wins.
//   - A repo that has published no release at all is described by its highest
//     stable version tag, without a notes URL.
//   - A repo whose releases are all ruled out above, or that has neither releases
//     nor version tags, is refused with [ErrNoRelease].
//   - A stable tag newer than the latest release gives a warning, not a card.
//
// In both the highest version wins, not the newest date, so a late fix to an old
// version doesn't replace a newer one. A refresh never goes back to a lower version,
// except when the card's own version was retracted.
//
// A release whose tag moved to another commit after the card recorded it is
// never adopted: [Builder.Refresh] returns a [RetaggedError].
//
// Everything a repo says about itself is untrusted: its description, its
// .otto/guidance.yaml and its go.mod. Text that fails the checks of spec section
// 6.8 is left out of the card and named in [Result.Warnings].
package ingest
