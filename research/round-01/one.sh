#!/bin/bash
# Run from a copy outside this repo; see README.md
# one.sh task arm rep
B=$(cd "$(dirname "$0")" && pwd); D=$B/runs/$1-$2-$3; rm -rf "$D"; mkdir -p "$D/w"; cd "$D/w"
git init -q .
if [ "$2" = cards ]; then mkdir .otto; cp -r "$B/cards" .otto/cards; mv .otto/cards/CLAUDE.md CLAUDE.md; fi
command claude -p "$(cat $B/prompts/$1.txt)" --model sonnet --setting-sources project --strict-mcp-config \
 --permission-mode acceptEdits --allowedTools "Bash(swift:*)" "Bash(ls:*)" "Bash(cat:*)" "Bash(.build/debug/$1:*)" "Read(./**)" "Edit(./**)" "Write(./**)" WebFetch --max-budget-usd 2 --output-format json </dev/null >"$D/out.json" 2>"$D/err.txt"
swift build >"$D/build.txt" 2>&1; echo $? >"$D/build.rc"
python3 -I $B/tests/test.py $1 "$D/w/.build/debug/$1" >"$D/tests.json" 2>&1
