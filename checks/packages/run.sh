#!/bin/sh
# Runs the checks behind ledger/guidance. Each directory below go/ is a module of
# its own with pinned versions, so the project itself depends on none of the packages.
#
#   checks/packages/run.sh             all of them
#   checks/packages/run.sh jwt pgx     only these
#
# Needs Go, and a C compiler for go-sqlite3 and gorm. The first run downloads the
# modules; after that it works offline. Nothing connects beyond loopback.
set -u
cd "$(dirname "$0")/go" || exit 1
export GOWORK=off GOFLAGS=-mod=readonly
[ $# -gt 0 ] || set -- *
failed=
for name; do
	if out=$(cd "$name" && go vet ./... 2>&1 && go test -count=1 ./... 2>&1); then
		echo "ok    $name"
	else
		echo "FAIL  $name"
		echo "$out"
		failed="$failed $name"
	fi
done
[ -z "$failed" ] || { echo "failed:$failed"; exit 1; }
