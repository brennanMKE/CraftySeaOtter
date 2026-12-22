#!/bin/bash
# setup.sh <repo>: builds otto and the datasets from the repo's current commit
# into ./setup, signed with a throwaway key. Every run then uses the same cards.
set -e
B=$(cd "$(dirname "$0")" && pwd); R=$(cd "$1" && pwd); S=$B/setup; rm -rf "$S"; mkdir -p "$S/bin" "$S/key"
(cd "$R" && git diff --quiet HEAD && git rev-parse HEAD >"$S/commit" && go build -o "$S/bin/otto" ./cmd/otto && go build -o "$S/key/reg" ./cmd/otto-registry)
"$S/key/reg" key new "$S/key/k" | grep -oE '[A-Za-z0-9+/]{43}=' >"$S/key/pub"
"$S/key/reg" dataset build --ledger "$R/ledger" --out "$S/key/out" --key "$S/key/k"
cp -R "$R/skill/otto" "$S/skill"; export OTTO_HOME="$S/home"
"$S/bin/otto" init --source "$S/key/out/public" --key "$S/key/pub"
"$S/bin/otto" add go-macos; "$S/bin/otto" add swift-macos; "$S/bin/otto" sync; rm -rf "$S/key"
