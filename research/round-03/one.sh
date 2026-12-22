#!/bin/bash
# one.sh <task> <none|otto> <run>. Run from a copy outside this repo; see README.md.
# Needs setup.sh first. AGENT=reference copies the reference solution instead of
# calling a model, to test this harness.
B=$(cd "$(dirname "$0")" && pwd); D=$B/runs/$1-$2-$3
[ -f "$B/reference/$1/go.mod" ] && LANG_=go || LANG_=swift
rm -rf "$D"; mkdir -p "$D/w"; cd "$D/w" || exit 1
git init -q .
TOOLS=("Bash(ls:*)" "Bash(cat:*)" "Bash(mkdir:*)" "Bash(curl:*)" "Read(./**)" "Edit(./**)" "Write(./**)" WebFetch)
if [ $LANG_ = go ]; then TOOLS+=("Bash(go:*)" "Bash(./$1:*)"); BUILD="go build -o $1 ."; BIN=$D/w/$1
else TOOLS+=("Bash(swift:*)" "Bash(.build/debug/$1:*)"); BUILD="swift build"; BIN=$D/w/.build/debug/$1; fi
if [ "$2" = otto ]; then
  mkdir -p .claude/skills; cp -R "$B/setup/skill" .claude/skills/otto
  export PATH="$B/setup/bin:$PATH" OTTO_HOME="$B/setup/home"; TOOLS+=("Bash(otto:*)" Skill "Read($B/setup/home/**)")
fi
if [ "$AGENT" = reference ]; then cp -R "$B/reference/$1/." .; echo '{}' >"$D/out.json"
else command claude -p "$(cat "$B/prompts/$1.txt")" --model sonnet --setting-sources project --strict-mcp-config \
  --permission-mode acceptEdits --allowedTools "${TOOLS[@]}" --max-budget-usd 3 \
  --output-format stream-json --verbose </dev/null >"$D/stream.jsonl" 2>"$D/err.txt"
  tail -1 "$D/stream.jsonl" >"$D/out.json"; fi
$BUILD >"$D/build.txt" 2>&1; echo $? >"$D/build.rc"
python3 "$B/tests/$1.py" "$BIN" >"$D/tests.json" 2>"$D/tests.err"
