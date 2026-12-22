# Round 3: tasks written by someone else, with the real `otto`

2026-12-21. Issue 0024. **Status: ready, not run.** The plan below was written before any run.

## Question

Do agents that have `otto`, its skill and today's cards ship fewer defects than the same agents without them, and at what cost?

## Setup

- **Tasks:** 12 small programs (7 Go, 5 Swift) in `prompts/`, with 246 hidden tests in `tests/`. `why.md` gives the reason for each harder test. For every task a reference solution passes everything and a careless one fails at least 3 tests.
- **Author:** a separate agent that was told nothing about the experiment and didn't read the cards. It was not fully blind: its starting context included this project's `AGENTS.md` and recent commit titles.
- **Sides:** `none` has the prompt only. `otto` also has the `otto` command, its synced datasets and the skill in `.claude/skills/otto`. The prompt never mentions `otto`, so this also tests whether the skill is used at the right time.
- **Fixed inputs:** `setup.sh` builds everything from one commit and records it. Cards, skill and tasks don't change during the round.

## How it will be judged

- **Main measure:** failed hidden tests per run, averaged within each task and then across the 12 tasks. A task counts once, however many tests it has. A program that doesn't build fails all its tests.
- **Uncertain tests:** the author doubted that 9 tests are fair. They are excluded from the main measure and reported separately. The list is `UNSURE` in `sum.py`.
- **Cards help** if the `otto` side has at least 25% fewer failures, and is better on more tasks than it is worse.
- **Also reported:** cost, time, how often `otto` was used, and every task where the `otto` side did worse.
- **Runs:** 3 a side for each task, 72 in all. If the result is close to the line, 2 more a side for every task, not only the close ones.
- **After the runs:** for each difference, read the programs to see whether a card caused it. A difference no card explains is noise until shown otherwise.

At round 2's prices this costs about $30 to $45 at list price.

## Running it

From a copy outside this repo:

```bash
./setup.sh <path to this repo>
AGENT=reference ./one.sh nextrun none 0   # tests the harness, no model
./one.sh nextrun otto 1                   # one real run
python3 -I sum.py
```

It needs Claude Code, Go, Swift and Python 3, and downloads Go and Swift packages.
