# Round 1: do cards change what agents build?

2026-12-21. Issue 0024. **Answer: not yet shown.** Agents without cards did as well on every test. The most useful result was a fault in one of our cards.

## Setup

Three Swift command-line tasks, each run 3 times with cards and 3 times without: 18 runs of Claude Sonnet through Claude Code. The prompts, model and tools were the same. The runs with cards also had five hand-written cards and a short `CLAUDE.md` telling the agent to check them. Hidden tests ran against each finished program.

## Results (averages of 3 runs)

| Task | Side | Component used | Hidden tests | App code, lines | Cost at list price |
|---|---|---|---|---|---|
| Encrypt files with a passphrase | Without | CryptoKit + CommonCrypto, 3 of 3 | 10/10 | 113 | $0.18 |
| | With | The same, 3 of 3 | 10/10 | 119 | $0.19 |
| Extract from messy HTML | Without | SwiftSoup, 3 of 3 | 12/12 | 168 | $0.20 |
| | With | SwiftSoup, 3 of 3 | 12/12 | 92 | $0.24 |
| Read RSS, RDF, Atom, JSON Feed | Without | Own parser on XMLParser, 3 of 3 | 12/12 | 527 | $0.60 |
| | With | **Tried FeedKit, rejected it, own parser**, 3 of 3 | 12/12 | 403 | $0.63 |

## What we learned

1. **For well-known components, the model already knows.** It chose CryptoKit, CommonCrypto and SwiftSoup without help. Cards for famous packages may add little with a strong model.
2. **The FeedKit card left out what mattered.** All three agents followed it, tested the package and rejected it. We confirmed the cause in FeedKit 10.10.4: one unreadable date (`<pubDate>yesterday</pubDate>`) or one `&nbsp;` makes the whole feed fail. A good `avoid_when` or `pitfalls` entry would have saved each agent that work.
3. **Agents don't follow cards blindly.** They checked the claim against the package, which is what we want.
4. **Each of the three agents repeated the same investigation.** That is the best argument here for a registry: the first agent's finding should have reached the other two. It points to flags and pitfalls as the core value, more than discovery.
5. **The feed task looks like a real gap:** three agents each wrote about 400 lines of tolerant feed parser. It could be a first shared package, or a fix offered to FeedKit.

## Limits

- Three runs a side is too few to trust the differences in lines or cost. The shorter HTML code may come from the instruction to keep a package in one small file.
- Every run passed every hidden test, so the tests can't separate the two sides. They need to be harder.
- One model, one language, and tasks chosen by the author of the cards.

## Round 2

- Add the verified FeedKit pitfalls to its card, change nothing else, and see whether agents decide faster.
- Choose tasks where the model is unlikely to know the best component: new, specialized or recently changed packages, and private ones.
- Add one full small app, to test blueprints.
- Make the hidden tests harder, and run at least 5 times a side.

## Run it again

`./one.sh <feeds|extract|vault> <none|cards> <run number>` does one run and `python3 -I sum.py` prints the table in `results.txt`. It needs Claude Code and a Swift toolchain, and uses paid model calls. Run it from a copy outside this repo, so the agents don't see the project's `AGENTS.md`.
