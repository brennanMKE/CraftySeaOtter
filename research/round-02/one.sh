#!/bin/bash
# one.sh task arm rep. Run from a copy outside this repo; see README.md
B=$(cd "$(dirname "$0")" && pwd); D=$B/runs/$1-$2-$3; rm -rf "$D"; mkdir -p "$D/w"; cd "$D/w"
[ -d "$B/arms/$1-$2" ] && cp -R "$B/arms/$1-$2/." .
git init -q .
agent() { # prompt out
 command claude -p "$(cat $B/prompts/$1.txt)" --model sonnet --setting-sources project --strict-mcp-config --permission-mode acceptEdits \
  --allowedTools "${TOOLS[@]}" "Bash(ls:*)" "Bash(cat:*)" "Read(./**)" "Edit(./**)" "Write(./**)" WebFetch --max-budget-usd 4 --output-format json </dev/null >"$D/$2.json" 2>"$D/$2.err"; }
case $1 in
 feeds|recur) TOOLS=("Bash(swift:*)" "Bash(.build/debug/$1:*)"); agent $1 out
  swift build >"$D/build.txt" 2>&1; echo $? >"$D/build.rc"; python3 $B/tests/$1.py "$D/w/.build/debug/$1" >"$D/tests.json" 2>"$D/tests.err";;
 gallery) TOOLS=("Bash(go:*)" "Bash(mkdir:*)" "Bash(curl:*)" "Bash(./gallery:*)"); agent $1 out
  go build -o gallery . >"$D/build.txt" 2>&1; echo $? >"$D/build.rc"; python3 $B/tests/gallery.py ./gallery >"$D/tests.json" 2>"$D/tests.err";;
 chores) TOOLS=("Bash(go:*)" "Bash(mkdir:*)" "Bash(curl:*)" "Bash(./chores:*)"); agent $1 out
  go build -o chores . >"$D/build.txt" 2>&1; echo $? >"$D/build.rc"; cp chores ../chores1; python3 $B/tests/chores.py ./chores 1 >"$D/tests.json" 2>"$D/tests.err"
  printf 'chores\n' >>.git/info/exclude; git add -A; git -c user.name=t -c user.email=t@t commit -qm one
  agent chores-change out2; go build -o chores . >"$D/build2.txt" 2>&1; echo $? >"$D/build2.rc"; python3 $B/tests/chores.py ./chores 2 ../chores1 >"$D/tests2.json" 2>"$D/tests2.err"
  git add -A; git diff --cached --shortstat >"$D/diff.txt";;
esac
