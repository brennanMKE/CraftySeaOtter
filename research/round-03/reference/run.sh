#!/bin/bash
# Builds every reference and naive solution, runs its tests, writes results.txt. run.sh [id ...]
R=$(cd "$(dirname "$0")" && pwd)
ids=${*:-"filedrop unpack nextrun bankbook pullorders runjobs lockbox stockroom sortshots mkics fetchlist maskrun"}
{
echo "$(date '+%Y-%m-%d %H:%M')  $(go version | cut -d' ' -f3)  $(swift --version 2>/dev/null | grep -o 'Swift version [0-9.]*' | head -1)"
for id in $ids; do for v in "" -naive; do
  cd "$R/$id$v" || exit 1
  if [ -f go.mod ]; then go vet . && go build -o $id . || { echo "$id$v: BUILD FAILED"; continue; }; bin=./$id
  else swift build >/dev/null 2>&1 || { echo "$id$v: BUILD FAILED"; continue; }; bin=.build/debug/$id; fi
  s=$(date +%s)
  python3 "$R/../tests/$id.py" $bin > "${TMPDIR:-/tmp}/r3.$$"; t=$(( $(date +%s) - s ))
  python3 -c '
import json,sys
r=json.load(sys.stdin); f=[k for k in r if not r[k]]
print("%-18s %2d/%2d passed" % (sys.argv[1], len(r)-len(f), len(r)) + "  (%s s)" % sys.argv[2] + ("".join("\n    failed: "+k for k in f)))' "$id$v" "$t" < "${TMPDIR:-/tmp}/r3.$$"; rm "${TMPDIR:-/tmp}/r3.$$"
done; done; } | tee "$R/results.txt"
