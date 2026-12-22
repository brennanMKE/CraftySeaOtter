# Round 2: harder tasks and an unfamiliar package

2026-12-21. Issue 0024. **Answer: a first positive signal, at a higher cost.** The round was stopped early: 26 of 35 new runs finished. The 6 feed runs from round 1 are included below. The chores app, which tests blueprints, has no result.

## Results

| Task | Side | Runs | Hidden tests | App code, lines | Cost at list price |
|---|---|---|---|---|---|
| Recurring events (Swift) | No card | 5 | 18/19 in every run | 441 | $0.47 |
| | Card with pitfalls | 3 | 19/19 in every run | 387 | $0.66 |
| Private photo gallery (Go) | No card | 5 | 24/24 | 588 | $0.38 |
| | Poikile card | 4 | 24/24 | 338 | $0.55 |
| Feed reader (Swift) | No card | 5 | 24/24 | 510 | $0.60 |
| | Round 1 card | 5 | 24/24 | 384 | $0.61 |
| | Card with FeedKit's faults | 5 | 24/24 | 471 | $0.62 |

## What we learned

1. **A pitfall prevented a bug.** All 5 agents without the card mishandled an event that falls in the daylight-saving gap; all 3 with it got it right.
2. **A card introduced a package the model didn't know.** All 4 agents with the card used Poikile and none did without it. They wrote about 40% less code. The programs tested equally well.
3. **Cards cost more here,** about 40% on both of those tasks, and recurring events took about twice as long. Agents read an unfamiliar package's source before trusting it.
4. **A better `avoid_when` changed the choice but saved nothing.** All 5 agents skipped FeedKit because of its card, at the same cost as investigating it.

## Limits

- **The recurrence card states the rule that the failing test checks,** and one person wrote both. The expected answers come from `python-dateutil`, but the choice of cases does not. Treat result 1 as a sign, not proof.
- The side with recurrence cards has 3 runs, and unfinished runs may have been the slow ones.
- Most runs passed everything, so the tests still separate the sides poorly.
- One model, and the Poikile card describes a package by this project's owner.

## Next

- Tasks and hidden tests written by someone who hasn't seen the cards.
- Finish the chores app: 3 runs a side, with a second agent changing each app.
- Try to lower the cost of trust: a card that says what was checked, by whom and at which commit.

## Run it again

Run from a copy outside this repo: `./one.sh <task> <arm> <run>`. `jobs.txt` lists the jobs and `python3 -I sum.py` prints `results.txt`. It needs Claude Code, Go, Swift and Python with Pillow, and uses paid model calls.
