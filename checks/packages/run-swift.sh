#!/bin/bash
# Runs the checks behind the guidance for Swift packages, one after another.
# Run: checks/packages/run-swift.sh [name ...]    (no name: all of them)
#
# A check passes when it exits 0 (every line starts with "ok") and prints
# exactly what its expected.txt holds. UPDATE=1 records expected.txt instead.
# The first run fetches the pinned packages; after that no network is needed.
set -u
root="$(cd "$(dirname "$0")/swift" && pwd)"
names=("$@")
if [ $# -eq 0 ]; then
    for manifest in "$root"/*/Package.swift; do names+=("$(basename "$(dirname "$manifest")")"); done
fi
failed=0
for name in "${names[@]}"; do
    dir="$root/$name"
    log="$dir/.build/check-build.log"
    mkdir -p "$dir/.build"
    if ! swift build --package-path "$dir" --only-use-versions-from-resolved-file >"$log" 2>&1; then
        echo "FAIL $name: does not build; see $log"
        failed=1
        continue
    fi
    output="$("$(swift build --package-path "$dir" --show-bin-path)/check" 2>"$dir/.build/check-stderr.log")"
    status=$?
    if [ $status -ne 0 ]; then
        echo "FAIL $name: exit status $status"
        echo "$output" | grep -v '^ok ' | grep -A1 '^FAIL'
        failed=1
    elif [ "${UPDATE:-}" = 1 ]; then
        echo "$output" >"$dir/expected.txt"
        echo "ok   $name: recorded"
    elif ! diff <(echo "$output") "$dir/expected.txt" >"$dir/.build/check-diff.log"; then
        echo "FAIL $name: output differs from expected.txt"
        cat "$dir/.build/check-diff.log"
        failed=1
    else
        echo "ok   $name"
    fi
done
exit $failed
