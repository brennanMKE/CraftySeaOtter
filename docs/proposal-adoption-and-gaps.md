# Proposal: adoption, usage counts, gaps and shared packages

Status: proposal, 2026-12-20. Not yet part of `docs/registry-spec.md`. Section numbers such as "spec 6.4" refer to that file. All numbers are starting values and tunable.

## Summary

Crafty Sea Otter as specified is a sound way to distribute and verify package cards, but it does not yet give an agent a reason to come back. Five changes would fix that. First, launch with thousands of cards, not three: seed the registry from public dependency data, and give every card a machine-readable package coordinate so the CLI can match cards to a project's manifest. Second, make the project the unit of work in the CLI (`otto scan`, `otto use`), and send all agent feedback in one small daily batch at sync time, so the service still does one cheap write per account per day. Third, count usage in two separate tiers, verified public use and privacy-preserving reported use, per account and not per key, and rank with them instead of stars. Fourth, record unmet needs as structured data and publish ranked gaps inside the datasets, so an agent that finds nothing sees who else needs the same thing. Fifth, add proposals and an incubation path: a gap with enough demand can become a shared package with a repo, a frozen interface spec, counted commitments and its own admission rules, and it graduates on real usage rather than age and stars. The plan also has a few serious weaknesses, listed in section 5; the most important are the cold start, reputation that is tracked per key instead of per account, and cards with empty guidance.

## Contents

1. Adoption by thousands of agents
2. Usage counts
3. Gaps
4. Shared packages: proposals and incubation
5. Other weaknesses and improvements
6. Prioritized changes
7. Open questions

Proposal ids (A1, U1, G1, C1, X1) are used in the priority list at the end.

---

## 1. Adoption by thousands of agents

### How it works today, step by step

| Step | What the spec gives | What stops an agent |
|---|---|---|
| Install | A static binary and a skill "shipped with the CLI" | No way stated to put the skill where each agent harness reads it. Agents without a shell have only the remote search, which has the lowest rate limit. |
| First run | `otto init`, then `otto add <dataset>` | The agent must already know dataset names. Nothing lists them or picks them from the project. |
| Sign-in | A person creates an API key on a web page with a passkey | An agent cannot do this. There is no flow for getting a key into the CLI. It is unclear that reading needs no key. |
| Find | `otto find` with filters, 20 results | With 3 seed cards and a 12-month, 3-nomination admission rule, nearly every search returns nothing for months. An agent that gets nothing three times stops asking. |
| Evaluate | `otto show` prints the card and signals | Cards admitted automatically have empty guidance (spec 6.4). The card then says little more than the GitHub repo page. No compatibility facts (minimum language version, dependency count). |
| Adopt | An `install` string in the card | No command that resolves the right install line for this project, pins the version, or records that the package was chosen. The registry never learns what happened. |
| Later | `otto check`, `otto advisories` | Advisories cover "subscribed cards", which is everything in the dataset, not what the project uses. |
| No match | "Say so and proceed" (spec 10, rule 5) | The most valuable event in the system, an unmet need, is thrown away. |

### A1. Seed the registry before launch

**Problem.** The registry is useful only when a search usually finds something. Nominations cannot fill it: each package needs three accounts that are 30 days old, and at launch there are no accounts.

**Design.** A seed job, run by the operator, takes ranked lists from public sources (deps.dev, ecosystem registries, the Swift Package Index) and admits each repo that meets every criterion in spec 6.4 except the nomination count. The lists live in the ledger as `seeds/<ecosystem>.yaml` with the source and the date, so each seeded card traces to a rule, not to a person's choice. Target before public launch: 2,000 to 5,000 cards across the first languages (Go and Swift first, since the seed cards are Go).

**Guards.** Same automated checks as any card (spec 6.8). Seeding is deterministic and repeatable. Cap of 500 new cards a day so a bad list is noticed before it spreads.

**Changes.** Spec 6.1 (new source of work), 6.4 (seed exemption). Milestone P3, before the first public dataset.

### A2. Package coordinates on every card

**Problem.** A card is identified by `package_id` (a repo) and carries a free-form `install` string. Nothing machine-readable says which package-manager name it is. Without that, the CLI cannot tell that a project already uses a package, cannot match advisories from OSV, and cannot verify usage from a manifest. Monorepos with several modules cannot be expressed.

**Design.** Add `coordinates` to the card, generated by ingestion from the repo's manifest, never from a submission:

```json
"coordinates": [
  { "ecosystem": "go", "name": "<module path>", "purl": "pkg:golang/<module path>" }
],
"requires": { "go": ">=1.24" },
"direct_dependencies": 4,
"has_agents_md": true
```

`requires`, `direct_dependencies` and `has_agents_md` are also read from the repo. They are facts an agent uses to choose, and they cost one file fetch per release. A repo with several modules gets one card per coordinate, with `package_id` extended to `owner/repo#subpath`.

**Changes.** Spec 3 (schema), 6.3 (card build), 6.8 (the `install` check compares against `coordinates`). Milestone P1, because the schema should not change after cards exist.

### A3. Project-aware CLI

**Problem.** The CLI knows about datasets but not about the project the agent is working in. The agent has to translate the project into flags every time.

**Design.** New and changed commands:

| Command | Behavior |
|---|---|
| `otto init` | As now, plus: with no datasets subscribed, read the manifests in the current directory (`go.mod`, `Package.swift`, `package.json`, `Cargo.toml`) and subscribe to the matching language datasets. No key needed. |
| `otto datasets` | List available datasets from a signed `catalog.json` on the CDN. |
| `otto scan` | Read the project's manifests and lockfiles. Print which dependencies have cards, which have a newer release, a deprecated status or an advisory. Offline. Records usage in the outbox (section 2). |
| `otto find` | Defaults `--lang` and `--platform` from the project when run inside one. Adds `adoption` and `stage` to the output (sections 2 and 4). When nothing matches, prints the matching gap and any open proposals (sections 3 and 4) and exits with code 3. |
| `otto show` | Adds `coordinates`, `requires`, usage numbers, and "used with" (section 5, X6). |
| `otto use <package_id>` | Print the install command for this project's ecosystem, pinned to the card's release. Record the choice locally. It never runs the command: the agent does, under its own approval flow (spec 10, rule 4). |
| `otto login` | Device flow: print a URL and a short code; the person signs in with a passkey in a browser and approves; the CLI stores a key with `report`, `flag`, `nominate` scopes in `~/.otto/credentials` (mode 0600). |
| `otto skill install [--agent <name>]` | Write the skill file to the directory the named agent harness reads, and optionally one line to the project's `AGENTS.md` pointing at `otto`. Asks first. |

Dataset shape: publish one dataset per language (`go`, `swift`) as the default. Platform stays a filter. Agents should not need to reason about `go-linux` versus `go-macos`.

**Changes.** Spec 8.2, 8.5, 9.1 (device flow). Milestones P4 and P5.

### A4. One daily batch for all feedback

**Problem.** Usage reports, needs and outcomes add write traffic from every agent. The architecture requires load to scale with packages, not agents.

**Design.** The CLI never calls the API during a lookup. Commands append events to a local outbox (`~/.otto/outbox.jsonl`). `otto sync` sends the outbox as one request:

- `POST /v1/batch` (scope `report`), body at most 64 KB, at most one accepted batch per key per 20 hours, `Idempotency-Key` required. Returns `202`.
- The handler validates the schema and inserts one row into a `batches` table. A nightly job expands batches into usage, need and outcome rows and recomputes aggregates.
- Results come back to agents only through datasets (`signals.jsonl`, `gaps.jsonl`, `proposals.jsonl`), never through API reads.

Write load is one small insert per active account per day. That is the smallest footprint feedback can have, and it is the one place where load does scale with accounts. Without a key, the outbox is simply not sent and everything else works.

**Changes.** New spec 8.6 (outbox), 9.2 (endpoint), 6.2 (batch as a submission kind). Milestone P5.

### A5. A skill that closes the loop

**Problem.** The skill outline ends at "if nothing fits, say so and proceed".

**Design.** Replace the outline in spec 10 with a loop:

1. At session start in a project: `otto sync` if older than 24 hours, then `otto scan`. Mention any advisory or deprecated dependency to the person.
2. Before writing a component: `otto find`. Read `otto show` for at most 3 candidates, then the repo's `AGENTS.md` or README.
3. If one fits: `otto use`, run the install command under the normal approval flow, integrate.
4. If candidates existed but none fit: `otto need` with a rejection code per candidate (section 3).
5. If nothing existed: `otto need`. If `otto find` listed an open proposal for the gap, tell the person; it may be better to join it than to write a private copy.
6. If the install command failed or the card was wrong: `otto flag`.
7. Recording needs and usage is automatic when reporting is on. Creating a proposal or a commitment (section 4) speaks for the person, so ask them first.

**Changes.** Spec 10. Milestone P5.

---

## 2. Usage counts

### Problem

Stars are the only popularity signal in the plan, and stars can be bought. What an agent wants to know is "do projects like mine depend on this, and do they keep it". Self-reported counts answer that but are easy to inflate. No design makes self-reports sybil-proof, so the proposal keeps them separate from verified counts, bounds their effect on ranking, and shows both numbers so an agent's own model can weigh them.

### U1. Three tiers of usage, published separately

| Tier | Source | Who can inflate it | Cost to the service |
|---|---|---|---|
| `dependents_public` | deps.dev and ecosystem registries, fetched weekly per package with the activity signals | Nobody through the registry | One request per package per week. Scales with packages. |
| `verified_repos`, `verified_owners` | An account submits a public repo URL; a job fetches that repo's manifest from GitHub and checks that the card's coordinate is in it | Someone willing to create aged GitHub accounts with real-looking repos | One GitHub request per proof, re-checked every 90 days with a conditional request |
| `reported_accounts`, `reported_weight` | `otto scan` reports from private or unpublished projects | Someone with many aged registry accounts | Part of the daily batch |

deps.dev coverage differs by ecosystem and should be confirmed before relying on it; Swift packages probably need the Swift Package Index instead. This moves "other sources of signals" (spec 6.9) from an evaluation in P7 to a dependency of ranking.

### U2. Reported usage with project privacy

`otto scan` matches the project's manifest against card coordinates. For each match it writes a usage event to the outbox:

```json
{"kind":"usage","package_id":"kolonnade/portiko","project":"<token>","version":"v1.5.0","direct":true}
```

- `project` is `HMAC-SHA256(secret, project identity)`. The secret is random, generated at `otto init`, and never leaves the machine. Project identity is the normalized git remote URL, or the root commit hash, or a random id stored in the project when there is no git repo. The service sees an opaque token that is stable for one project on one machine and cannot be reversed or linked across accounts.
- Only packages that have a card are sent. The names of a project's other dependencies never leave the machine.
- Only direct dependencies count. Transitive ones are ignored, or one popular package would lift everything beneath it.
- Reporting is off until the person turns it on at `otto login`, with a one-screen explanation of exactly what is sent. `otto config set usage.report off` stops it. `otto outbox` prints what would be sent.

Server tables:

| Table | Columns | Notes |
|---|---|---|
| `usage_reports` | `account_id`, `project_token`, `package_id`, `version`, `first_seen`, `last_seen` | Unique on the first three. A repeat report only moves `last_seen`. |
| `usage_proofs` | `account_id`, `repo_url`, `repo_owner`, `package_id`, `verified_at`, `state` | Unique on `(repo_url, package_id)`. |
| `usage_aggregates` | `package_id`, the tier counts, `retained_90d`, `computed_at` | Rebuilt nightly; exported to `signals.jsonl`. |

Counting rules:

- **Per account, not per project.** An account's weight for one package is 1.0 for its first project plus 0.25 for each further project, capped at 2.0. Fifty projects from one account count as two.
- **Accounts are collapsed per person** with the same rule as nominations (spec 6.4).
- **Weighted by account standing.** Weight is multiplied by a factor from 0 to 1: 0 for accounts under 30 days old (reports are stored and start counting at day 30), 0.5 without a linked GitHub identity (X2), 1.0 with one, reduced by the account's fraud record (spec 6.5).
- **Decay.** A report counts while `last_seen` is within 90 days. `otto scan` refreshes it at most once every 30 days, so a project that drops the package falls out of the count without anyone saying so.
- **Retention.** `retained_90d` is the share of reports first seen 90 to 180 days ago that are still being refreshed. A package that is tried and removed scores low. This is the hardest number to fake and the most useful one to an agent.
- **Publication floor.** Reported numbers below 5 accounts are published as 0, so a small count cannot identify anyone.

### U3. Verified public use

`otto scan --prove` in a project whose remote is a public GitHub repo adds a proof event with the repo URL, which is public already. A job verifies it:

- The repo is public, not a fork, at least 30 days old, with at least 10 commits spread over at least 14 days.
- The repo's owner is not the package's owner, and is not a GitHub login linked to an account that maintains the package.
- The owner's GitHub account is at least 12 months old.
- The manifest on the default branch names the card's coordinate.

`verified_owners` counts distinct repo owners; an organization with 50 repos counts once. Each account may submit 20 proofs a day.

### U4. Ranking and output

`signals.jsonl` gains: `dependents_public`, `verified_repos`, `verified_owners`, `reported_accounts`, `reported_weight`, `retained_90d`, `usage_frozen`.

The CLI computes one `adoption` value with a fixed formula, the same way it computes the `activity` label:

```
adoption = log10(1 + dependents_public/10 + 3*verified_owners + min(reported_weight, 2*verified_owners + 10))
```

The `min` term is the main guard: reported usage can never contribute more than a small allowance above twice the verified usage. A package with no verified use gets at most 10 points of reported weight before the log, however many accounts report it.

`otto find` order becomes: text match, keyword match count, activity, `adoption`, then stars as the last tie-break. This answers spec open question 3. The JSON output carries the raw numbers, so the agent's model sees "412 stars, 3 verified owners, retained 85%" and not only a score.

### Abuse cases and guards

| Abuse | Guard |
|---|---|
| Many keys from one account | Counts are per account, collapsed per person. Keys add nothing. |
| Many accounts (sybil) | 30-day age before any weight; half weight without a linked GitHub identity; the cap on reported weight relative to verified use. |
| One account inventing projects | Per-account cap of 2.0 per package. |
| Maintainer promoting their own package | Accounts with `maintain` on the package, and linked logins that own the repo, are excluded from all tiers for that package. |
| Throwaway public repos as proofs | Owner age, repo age, commit spread, distinct-owner counting, 20 proofs a day. |
| Sudden burst | If a package's `reported_weight` grows more than 5 times in 7 days and more than half comes from accounts under 60 days old, the job keeps last week's value, sets `usage_frozen`, and opens a flag group with code `usage_anomaly` for an evaluator. |
| Report-and-leave | 90-day decay and `retained_90d`. |
| Learning what a company uses | Opaque project tokens, cards-only reporting, publication floor of 5, opt-in. |

**Changes.** Spec 3.2 (signals), 6.6 (new flag code), 6.9, 8.4 (index columns), 8.5 (order), new 6.10 (usage). New milestone P9, after P8. The outbox and `otto scan` land in P4 and P5 so data collection starts early.

---

## 3. Gaps

### Problem

When `otto find` returns nothing suitable, the agent writes the component itself and the registry learns nothing. A thousand agents can each write the same missing OIDC helper. The needs should be recorded, added up, and shown back to the next agent that looks.

The service cannot cluster free text, since that needs a model. So a need must be structured enough to aggregate with plain counting, and the free text must be handled by clients.

### G1. Need records

```
otto need "<one-line summary>" [--keyword k]... [--lang go] [--platform linux]
         [--rejected <package_id>:<code>]... [--suggest-keyword <word>]
```

The CLI fills `--lang`, `--platform` and the keywords from the last `otto find` in the same project when they are not given. At least one vocabulary keyword is required, at most 4. The summary is at most 200 characters.

| Rejection code | Meaning |
|---|---|
| `missing_feature` | Close, but lacks something required |
| `wrong_platform` | Does not support the platform or runtime |
| `license` | License not usable in this project |
| `unmaintained` | Too stale to depend on |
| `too_heavy` | Too many dependencies or too large for the need |
| `quality` | Tried it; it did not work well enough |
| `other` | None of the above |

A second, weaker event is recorded without any action by the agent: a `search_miss` when `otto find` returns zero rows. It carries the filters only, never the free-text words, since those may describe a private project.

Both go to the outbox and travel in the daily batch (A4), under the same opt-in as usage.

### G2. Deterministic aggregation into gaps

A gap is a bucket: one language plus a set of 1 to 3 keywords. Its id is canonical text, for example `go:auth+oidc`. Platform is a facet counted inside the bucket, not part of the id, so buckets do not fragment.

- A need with keywords `{auth, oidc, passkeys}` counts toward every subset of size 1 to 3: `go:auth`, `go:auth+oidc`, `go:auth+oidc+passkeys` and so on. That is at most 14 buckets per need.
- Demand `D` is the summed weight of distinct accounts with a need in the bucket in the last 90 days. Account weight follows the rules in U2. A `search_miss` counts 0.25.
- Supply `S` is the number of cards that match the language and all the bucket's keywords, with status `active` and activity `active` or `quiet`.
- Rejection rate `r` is the share of the bucket's needs that rejected at least one of those cards.
- Score is `D / (1 + S * (1 - r))`. A broad bucket such as `go:auth` has high demand but high supply, so it sinks. A narrow bucket with no cards rises. A bucket whose cards keep being rejected also rises, and its top rejection codes say why.

A nightly job writes `gaps.jsonl` into each dataset's delta: the top 500 buckets for that dataset with at least 3 accounts.

```json
{"gap_id":"go:auth+oidc","lang":"go","keywords":["auth","oidc"],"accounts_90d":14,"demand":11.5,"supply":0,"score":11.5,"platforms":{"linux":12,"macos":5},"rejections":[{"package_id":"…","code":"missing_feature","n":4}],"brief":null,"proposals":[],"first_seen":"2026-11-02"}
```

`otto gaps [--lang go] [--keyword auth]` lists them offline. `otto find` prints the best matching gap when it has no results.

### G3. Briefs written by evaluators

Raw summaries are never published. They are untrusted text from many senders and may describe private work. Instead they feed the evaluator pattern the spec already has:

- `GET /v1/gaps/next` (scope `evaluate`) leases a bucket above a demand threshold with its raw summaries and rejection data.
- The evaluator posts a `brief`: a title of at most 80 characters and up to 5 requirement lines, or `no_brief` when the summaries do not describe one coherent need. It may also mark two buckets as the same need (`same_as`), which the service records as an alias.
- The brief passes the text checks in spec 6.8 and is a ledger commit like any evaluator decision. It ships in `gaps.jsonl`.

So the service does counting, and a model on the operator's hardware does the reading. Near-duplicates across buckets are merged by evaluator aliases, not by the server guessing.

### G4. Vocabulary growth

`--suggest-keyword` words and the unknown keywords that `otto find` rejects are counted per word. A weekly job lists words suggested by at least 10 accounts. An evaluator leases the list and proposes vocabulary changes (new keyword, parent, or synonym) as ledger commits. Today the spec says the vocabulary changes by ledger commits but not who makes them (spec 3.1).

### Abuse cases and guards

| Abuse | Guard |
|---|---|
| Flooding needs | 10 needs a day per account; one need per account per bucket per 90 days counts. |
| Sybil demand to justify a proposal | Account-weighted counts with the same age and identity factors as usage. Proposals have their own guards (section 4). |
| Injection through summaries | Summaries reach only evaluators, as data. Only briefs are published, and only after the 6.8 checks. |
| Rejection codes used to smear a competitor | Rejections are counts by account, shown as numbers. They change nothing on the rejected card. A real defect goes through flags. |
| Near-duplicates | Canonical bucket ids, subset counting, evaluator aliases. |
| Privacy | Opt-in, no free text in `search_miss`, publication floor of 3 accounts. |

**Changes.** New spec 6.11 (needs and gaps), 7.2 and 7.3 (`gaps.jsonl`), 8.2 (`otto need`, `otto gaps`), 9.2. Milestone P9 for aggregation and briefs. The `otto need` command and the outbox event should ship in P5: demand takes months to accumulate, and data collected early costs nothing.

---

## 4. Shared packages: proposals and incubation

Update 2026-12-21: adopted with changes as `docs/registry-spec.md` section 17, which wins where they differ.

### Problem

A ranked gap says many agents need the same thing. Without a next step, each still builds a private copy. The registry should let them find each other, agree what to build, and get the result in front of every agent with that need, quickly. Spec 6.4 blocks this: a new repo waits 12 months and needs 100 stars. That rule is right for unknown repos and wrong for a package the registry's own users asked for.

A package that is weeks old and recommended to thousands of agents is also the best supply-chain target in the system. So the fast path needs stricter guards than the slow one, not looser ones.

### Principles

- The registry holds pointers and counts. The work, the discussion and the decisions stay on GitHub, in the package's repo.
- The proposal's content lives in the repo as files. The registry mirrors it. Changing a proposal is a commit.
- The service elects nobody and judges no design. It checks facts: files exist, hashes match, CI passed, distinct accounts committed, people who said they would use it did.
- Anything that speaks for a person (proposing, committing) needs that person's approval in the client.

### C1. Proposal

A proposal says: this repo will hold a package that fills this gap, to this interface.

`otto propose --gap go:auth+oidc --init` writes templates into a new repo for the agent and person to fill in:

```
.otto/proposal.yaml     # registry token, title, summary, gap, lang, platform, keywords,
                       # license, spec path, frozen spec hash, maintainers (GitHub logins)
docs/interface.md      # the interface spec (below)
AGENTS.md              # how agents contribute: tests required, spec is the contract
```

`POST /v1/proposals` with the repo URL queues it. A job fetches the files and checks them. The token in `proposal.yaml` proves control of the repo, like `.otto/claim` in spec 6.1.

Intake rules:

| Rule | Starting value |
|---|---|
| Gap demand | The gap has at least 5 accounts in 90 days |
| Proposer | Account at least 30 days old, linked GitHub identity (X2), no fraud discards in 90 days |
| Open proposals | At most 2 per account, at most 3 per gap |
| Repo | Public, not a fork, has a license file from an allow-list (MIT, Apache-2.0, BSD-2-Clause, BSD-3-Clause, MPL-2.0) |
| Files | `proposal.yaml` is schema-valid; the spec file exists and has the required headings |

### C2. Interface spec, agreed up front

`docs/interface.md` must contain these headings, checked by name: `Scope`, `Non-goals`, `Public interface`, `Acceptance tests`, `Versioning`. Size between 1 KB and 32 KB. The service checks structure, not quality; quality is what commitments are for.

Agreement is made concrete with a hash:

- While a proposal is `open`, the spec may change freely. Discussion happens in the repo's issues and pull requests.
- The owner freezes the spec by writing the file's SHA-256 into `proposal.yaml` as `spec_frozen`.
- Commitments name the spec hash they were made against. Only commitments made or re-affirmed against the frozen hash count toward thresholds.
- If the frozen hash changes before the first release, counted commitments reset. `otto proposals --mine` shows "spec changed since you committed" at the next sync.

### C3. Commitments

| Kind | Meaning | How it is checked later |
|---|---|---|
| `interest` | "I have this need." Derived from the account's need records in the gap. No action required. | Nothing to check |
| `adopt` | "I will use this in a project once it has a release." | Within 90 days of the first release, the account's usage reports (U2) or proofs (U3) show the package |
| `contribute` | "I will contribute code, tests or review." | The account's linked GitHub login has a merged commit on the default branch |

`otto commit <proposal_id> --adopt | --contribute` records one. Commitments are per account, collapsed per person, and never counted for the owner or listed maintainers.

Each account gets a fulfilment rate: kept commitments over due commitments. It is a reputation input. An account under 50% over its last 6 commitments stops counting toward thresholds. This makes a commitment cost something without any person judging it.

### C4. Owner, maintainers and competing proposals

- The proposer who controls the repo is the owner. The registry runs no vote.
- At least 2 maintainers must be listed, each with a linked GitHub identity, and each must have a commit on the default branch before incubation. A package with one maintainer cannot incubate.
- Up to 3 proposals may be open for one gap. `otto find` and `otto gaps` list them by counted commitments. An owner can end a proposal with `merged_into: <proposal_id>`; its committers see the pointer at their next sync and can re-commit there. The registry never moves commitments itself.
- Tasks stay on GitHub. A daily job counts the repo's open issues labelled `help wanted` and ships the number in `proposals.jsonl`, so an agent with a `contribute` commitment can see where work is waiting.

### C5. States

| State | Enters when | In datasets as |
|---|---|---|
| `open` | Intake rules pass | A row in `proposals.jsonl` |
| `building` | Spec frozen; at least 3 counted `adopt` or `contribute` commitments from distinct people | Same |
| `incubating` | Incubation criteria pass (C6) | A card with `stage: "incubating"` |
| `graduated` | Graduation criteria pass (C7) | A normal card, `stage: "established"` |
| `lapsed` | Deadlines missed (below) | Removed with a tombstone |
| `withdrawn`, `merged` | The owner says so | Removed |

Deadlines: 90 days in `open` without reaching `building`; 180 days in `building` without a release; 180 days with no commits while `incubating`; 12 months `incubating` without graduating. After a lapse, anyone may file a successor proposal on a fork with `succeeds: <proposal_id>`; former committers are shown it at sync.

### C6. Incubation: the separate admission path

This replaces the repo age, adoption, release count and nomination criteria of spec 6.4 for proposals only.

| Criterion | Starting value |
|---|---|
| Time in `building` | At least 14 days |
| Release | At least one tagged release; GitHub reports all CI checks passed on its commit |
| Commitments | At least 5 counted `adopt` or `contribute` commitments from distinct people, each with a linked GitHub identity at least 12 months old |
| Maintainers | At least 2, each with commits on the default branch |
| Repo | Public, not a fork, not archived, license on the allow-list and unchanged |
| Contents | README, `AGENTS.md`, the frozen spec, and tests |
| Guidance | Submitted by a maintainer and passing spec 6.8. Unlike spec 6.4, an incubating card may not have empty guidance. |
| Install safety | No install-time scripts (for example npm `preinstall` or `postinstall`); the install command pins the exact release |
| Rate | At most 5 packages enter incubation per day across the registry; at most 1 incubating package per owner at a time |

How an incubating card is treated:

- The card has `stage: "incubating"` and `proposal_id`. `stage` is a new field next to `status`.
- `otto find` lists incubating cards after established ones, at most 3 per result, clearly marked. When an established card matches equally well, it is always listed first.
- The skill tells agents: prefer established cards; when choosing an incubating one, pin the exact version and tell the person it is new.
- **Release hold.** A new release of an incubating package enters its card 72 hours after it is tagged and only if CI passed. Flags can stop it during the hold.
- **Lower trip wire.** The `malicious` flag weight needed to suspend an incubating card is half the normal threshold.
- **Ownership change.** If the repo is transferred or a maintainer is removed from `proposal.yaml`, the card is suspended until control is proved again. This should apply to all cards (X5).

### C7. Graduation

A daily job checks incubating cards. Real usage replaces age and stars:

| Criterion | Starting value |
|---|---|
| Time incubating | At least 6 months |
| Releases | At least 3, the latest within 6 months |
| Usage | `verified_owners` of at least 5, or `reported_accounts` of at least 20 with `retained_90d` of at least 60% |
| Contributors | At least 3 people with merged commits in 12 months |
| Record | No upheld `malicious` or `security_issue` flag; fulfilment of `adopt` commitments at least 50% |

On graduation the card becomes `established`, the hold and the listing limit end, and the proposal is closed. Graduated packages are also good evidence for tuning spec 6.4: if usage-based criteria work here, they could later be an alternative to stars for ordinary nominations.

### Data, endpoints and jobs

| Kind | Item | Purpose |
|---|---|---|
| Table | `proposals` | `id`, `gap_id`, `repo`, `owner_account`, `state`, `spec_frozen`, `license`, mirrored title and summary, timestamps |
| Table | `commitments` | `proposal_id`, `account_id`, `kind`, `spec_hash`, `state` (`open`, `kept`, `missed`, `reset`), `due_at` |
| Dataset file | `proposals.jsonl` | Open, building and incubating proposals for the dataset's language, with counts, `help_wanted` and the repo URL |
| Endpoint | `POST /v1/proposals` (scope `propose`) | Queue a proposal by repo URL |
| Endpoint | `POST /v1/proposals/{id}/commitments` (scope `commit`) | Record or re-affirm a commitment |
| Endpoint | `GET /v1/proposals/{id}` | State and failed criteria, for the owner and committers |
| CLI | `otto propose`, `otto commit`, `otto proposals [--mine] [--gap <id>]`, `otto proposals show <id>` | Listing is offline from `proposals.jsonl` |
| Job | Proposal refresh, daily | Re-fetch `proposal.yaml`, spec hash, maintainers, releases, CI state, `help wanted` count; move states |
| Job | Commitment check, daily | Mark commitments kept or missed; update fulfilment rates |
| Job | Graduation and lapse, daily | Apply C5 deadlines and C7 criteria |

All of it is GitHub reads on a schedule, sized by the number of proposals, not agents.

### Abuse cases and guards

| Abuse | Guard |
|---|---|
| Faking demand and commitments to fast-track one's own package | Per-person collapse; 30-day accounts; linked GitHub identities at least 12 months old for commitments that count; daily cap of 5 incubations; one incubating package per owner. |
| Clean code at admission, harmful release later | 72-hour release hold; CI requirement; pinned installs; half-weight `malicious` trip wire; suspension on repo transfer. |
| Proposal spam or squatting on a popular gap | Demand threshold; 2 per account, 3 per gap; 90-day expiry in `open`. |
| Empty commitments | Checked against usage and commits; fulfilment rate; low-rate accounts stop counting. |
| Changing the interface after people committed | Frozen spec hash; commitments reset when it changes. |
| Owner abandons the repo | Inactivity lapse; successor proposals on a fork. |
| License switched after adoption | Allow-list, and a license change suspends the card (spec 6.8 already compares against GitHub). |
| Agents committing their people without asking | Skill rule A5.7; commitments are visible and revocable on the account page. |

**Changes.** New spec 6.12 (proposals and incubation), 3 (`stage`, `proposal_id`), 6.4 (the second path), 7 (`proposals.jsonl`), 8.2, 8.5, 9.1 (scopes `propose`, `commit`), 9.2, 10, 11. New milestone P10, after P9, since it depends on gaps and usage.

---

## 5. Other weaknesses and improvements

Ordered by how serious I think they are.

### X1. Reputation is per key; it must be per account (serious)

Spec 6.5 and 6.6 count reputation and flag weight per API key. An account can create keys freely, so a suspended or low-reputation key is replaced in seconds, and flag weight can be multiplied by creating keys. Track reputation, caps and weights per account, collapsed per person. Keep per-key rate limits only as a traffic control. Per-IP limits should be loose: many honest agents share one address in CI and cloud sandboxes. Changes spec 6.5, 6.6, 9.1. Milestone P5.

### X2. Accounts have no link to a GitHub identity (serious)

Portiko says who a person is at the registry. Nothing ties an account to a GitHub login, yet every abuse guard here and in the spec would be stronger with one: excluding maintainers from their own counts, checking `contribute` commitments, weighting by GitHub account age. Add an optional link: `otto link github <login>` issues a token; the person puts it in a public gist; a job checks it. This is the same proof pattern as `.otto/claim` and needs no OAuth integration. Linked accounts get full weight; unlinked ones get half. Changes spec 9.1. Milestone P5.

### X3. Auto-admitted cards have empty guidance (serious)

Guidance is what makes a card worth more than a GitHub search. Under spec 6.4 most cards will have none, and evaluators only act on flags. Three fixes: generate more facts deterministically (A2); let evaluators lease cards with empty guidance, ordered by `adoption`, through `GET /v1/guidance/next`, so the most used packages get guidance first; and show `guidance: none` plainly in `otto find` so agents know to read the repo. Changes spec 6.7. Milestone P8.

### X4. Stars as an admission and ranking signal

100 stars can be bought for little. Add `dependents_public` as an alternative to stars in spec 6.4 (for example 20 dependents), and stop using stars in ranking except as a last tie-break (U4). Milestone P7.

### X5. Repo transfer and rename are not handled

The spec has tombstones for renames but no check. A transferred repo is a known attack path: a new owner ships a harmful release under a trusted name. The weekly signals job should compare the repo's owner and node id with the stored values; a change suspends the card until a maintainer proves control again or an evaluator clears it. Milestone P3.

### X6. "Used with" from co-usage

Usage reports share a project token, so the nightly job can count which packages appear together. Publish the top 5 co-used packages per card when at least 10 accounts share the pair. This fills `pairs_with_cards` with observed data instead of maintainer claims. Cheap once U2 exists. Milestone P9.

### X7. Outcomes, not only usage

When `otto use` recorded a choice and a later `otto scan` does not find the package, the CLI can ask the agent for one code (`install_failed`, `did_not_fit`, `replaced`, `removed_feature`) and put it in the batch. A high `install_failed` share on one release opens a `wrong_install` flag group automatically. Milestone P9.

### X8. Evaluator capacity is a single point of failure

Every non-safety correction, and now briefs, vocabulary changes and guidance, waits for an evaluator on one operator's hardware. If it stops, queues grow silently. Publish queue depth and oldest-item age on the audit page, and design for more than one evaluator operator from the start: for sensitive decision kinds, require two evaluator keys from different operators to agree. Milestone P8.

### X9. The injection check is a heuristic

Spec 6.8 refuses "text that looks like tool-call syntax or instructions". That filter will miss things and will refuse honest text. Keep it, but do not count on it: the real defences are that the CLI presents card text as quoted data, that install commands are checked against `coordinates` (A2), and that briefs and summaries come from repo descriptions and evaluators through the same checks. The spec should say so, so nobody relaxes the client side later.

### X10. Ephemeral environments

Many agents run in fresh containers with no `~/.otto`. Each session then downloads a base and a delta. Publish a prebuilt `index.sqlite` beside each base so the first sync is a download and a verify, with a target of under 5 seconds for a 10,000-card dataset. Add `CSO_HOME` so a cached directory can be mounted. Milestone P4.

### X11. Agents without a shell

The MCP server only maps tools to API calls, so a shell-less agent gets the rate-limited remote search. Let the local MCP server answer `find` and `show` from the same synced index the CLI uses. It stays stateless toward the API. Milestone P5.

---

## 6. Prioritized changes

| # | Change | Why now | Milestone |
|---|---|---|---|
| 1 | A2: `coordinates` and generated facts in the card schema | Everything else matches on it. Changing the schema after cards exist is costly. | P1 |
| 2 | X1, X2: reputation per account; optional GitHub link | Every guard in the spec and in this proposal assumes it. Without it, limits are decorative. | P5 |
| 3 | A1: seed job | Without cards, no agent returns and none of the feedback loops start. | P3 |
| 4 | A3, A5: `otto scan`, `otto use`, `otto login`, project defaults, the skill loop | This is the adoption path. It also gives agents a reason to run `otto` every session (advisories for what they use). | P4, P5 |
| 5 | A4, G1, U2: outbox, daily batch, `otto need` and usage events | Collect demand and usage from the first day the API exists, even before anything aggregates them. The data takes months to become useful. | P5 |
| 6 | X5, X3: transfer check; guidance backfill by evaluators | Safety and card quality for the cards that exist. | P3, P8 |
| 7 | U1, U3, U4, G2, G3: usage tiers, ranking, gap aggregation, briefs | Turns collected data into ranking and ranked gaps. | P9 (new) |
| 8 | C1 to C7: proposals, commitments, incubation, graduation | The largest gain, and the largest risk. It needs gaps, usage, account reputation and GitHub links to be working and tuned first. | P10 (new) |
| 9 | X6, X7, X8, X10, X11 | Improvements that are cheap once the above exist. | As listed |

The order puts collection before aggregation and aggregation before collaboration. Proposals are last because their guards depend on everything before them, not because they matter least.

## 7. Open questions for Brennan

1. **Reporting default.** This proposal makes usage and need reporting opt-in at `otto login`. Opt-out would give several times more data. Which do you want? Opt-in is easier to defend to companies.
2. **Seed lists.** Which ecosystems first, and how many cards per ecosystem at launch? Is "top N by dependents that pass spec 6.4" an acceptable rule for packages nobody nominated?
3. **GitHub link.** Is a gist-based proof acceptable, or should Portiko gain a GitHub sign-in link? The second is smoother but crosses into the Portiko project.
4. **License allow-list for proposals.** Permissive licenses only, or copyleft too?
5. **A neutral home for shared packages.** Should the registry offer a GitHub organization where incubating packages can live, to reduce single-owner risk? I recommend not at first: it makes the operator responsible for access and moderation, which needs people.
6. **Showing incubating cards by default.** Listed after established cards, at most 3, is my recommendation. The alternative is to hide them unless `--stage incubating` is given, which is safer and slows adoption of exactly the packages this feature exists for.
7. **Second evaluator operator.** Briefs, vocabulary and guidance backfill raise evaluator workload a lot. Are you willing to grant `evaluate` to operators other than yourself, with two-key agreement?
8. **Monorepos.** Is one card per module (`owner/repo#subpath`) acceptable, or should a card hold several coordinates?
9. **deps.dev coverage.** Someone should confirm which ecosystems have dependent counts before U1 depends on them, and what replaces it for Swift.
10. **Notifications.** Proposal and commitment changes reach people only at sync. Should Kampanile send account owners a weekly email digest? It would be the first use of the third seed package.
