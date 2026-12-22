# AGENTS.md

Guide for coding agents working in this repo. Read it before changing anything.

## What this project is

Crafty Sea Otter is a registry of reusable software components that AI coding agents check before writing new code. Agents sync datasets of package cards to disk, find a proven package by intent, and integrate it instead of generating their own.

- **Cards** describe a package: generated release facts plus guidance from maintainers or evaluators, checked automatically. **Built-in cards** describe what ships with a platform or language (macOS, Windows and Linux frameworks and libraries, standard libraries), so agents use those before adding a dependency.
- **Datasets** are tag-query views over cards, distributed as signed monthly bases and nightly cumulative deltas.
- **The CLI** syncs datasets and answers lookups offline. A thin MCP server handles registration, guidance submissions and stale reports.

Packages stay on their forge (GitHub). The registry does not host code, skills or MCP servers, and does not replace package managers.

## Status

Early development. The offline half works: cards are built from GitHub, vendor indexes and reviewed guidance; datasets are built, signed and synced from a directory or URL; `otto` searches them. There is no service, API, scheduled job or published dataset yet. P2 and later server work waits for the E0 comparisons (issue 0024).

## Where things are

| Path | Contents |
| --- | --- |
| `card/` | Go package for cards, schema 1. Other packages import it; read its doc comments first. |
| `dataset/` | Datasets: definitions, bases, deltas, manifests, signing, publishing and client sync. |
| `ingest/` | Builds package cards and signals from GitHub. `ledgerrepo/` writes them to a ledger. |
| `builtin/` | Built-in cards from the Go toolchain and Apple's indexes and SDKs. `builtin/checks/` proves their guidance. |
| `cmd/otto/`, `internal/` | The CLI, its index, config and safe output. |
| `cmd/otto-registry/`, `cmd/otto-builtin/` | Operator tools: seed cards, signals, keys and dataset builds; built-in cards. |
| `ledger/` | Draft contents of the future ledger repo: vocabulary, seed lists, cards, guidance, dataset definitions. Run `ledger/check.py` after a change. |
| `checks/packages/` | Runnable checks for package guidance: `run.sh` (Go), `run-swift.sh` (Swift). |
| `skill/` | The agent skill, with a test that runs every command it shows. |
| `docs/registry-spec.md` | The handoff spec. Source of truth for architecture, schema, CLI, MCP, security and phases. |
| `docs/architecture-guide.md` | Modular design explained for non-engineers, as building a house. Plain language; keep it in step with spec 3.5. |
| `docs/brand-guide.md` | Name, voice, mascot, palette, typography, vocabulary, domains, open brand decisions. |
| `docs/design-system.md` | Design tokens (light, dark, terminal), fonts, components, logo rules, Otto's character sheet and image prompts. Use it for any page or CLI color output. |
| `research/` | With-and-without comparisons (E0): tasks, cards, hidden tests and results, failures included. |
| `ledger/guidance/` | Reviewed guidance, `<owner>/<name>.yaml` (spec section 3). Each file names the directory in `checks/packages/` that verifies it. |
| `issues/` | Issue tracker: one `NNNN.md` per issue. Workflow and milestones in `issues/Issues.md`. |
| `README.md` | Public summary. Keep it in step with the docs. |

Read the spec section that covers your task before writing code. If code and spec disagree, raise it as an issue; don't silently diverge.

## Planned architecture (from the spec)

- **Language:** Go. The CLI is a single static binary.
- **Card storage:** canonical JSON (sorted keys, UTF-8), content-addressed by SHA-256, 8 KB cap per card.
- **Ledger:** a separate git repo, `registry-ledger`, with one rendered Markdown file per package. Audit trail, not distribution.
- **Distribution:** S3 through Poikile, CloudFront for public datasets. Manifests are signed with Ed25519; clients verify the signature and every file hash.
- **Client index:** SQLite FTS5 (BM25 plus tag filters), rebuilt fully after every sync.
- **Service:** a REST API. Clients call it with API keys; the MCP server is a stateless client of the API, not a second backend.
- **Auth:** Portiko (`~/Developer/Kolonnade/Portiko`) signs people in so they can create API keys. The registry is an OIDC relying party (`rp`). Portiko says who someone is; roles live in the registry's database.
- **Queues:** submissions and jobs are rows in PostgreSQL, drained by scheduled jobs.
- **Storage:** Poikile (`~/Developer/Kolonnade/Poikile`). Use its `store` layer for the registry's own key layout, its public bucket for CDN-served datasets, and `serve` for private datasets. Import it; don't copy it.

## Environments

| Environment | Hosts | Notes |
| --- | --- | --- |
| Preprod (now) | Not published | Single AWS EC2 host; sign-in through an existing Portiko provider. Dataset bytes come from S3 and a CDN, not the host. |
| Prod (later) | Own domain, once chosen | Separate signing key, buckets and OIDC client. |

This repo is public. Never write preprod hostnames, IP addresses or account ids into code, docs, issues or commit messages. Read the registry URL, issuer URL and CDN URL from `.env` (copy `.env.example`; `ENVIRONMENT` picks `PREPROD_*` or `PROD_*`). `.env` is git-ignored. Ask Brennan if you need the values. Details in spec section 15.

## Rules that must hold in code

These come from the spec. Treat them as invariants and test them.

- No inference in the service: no calls to language models anywhere in the server, jobs or CLI. Every decision is a deterministic check (spec section 1).
- Submissions (stale reports, nominations) are queued, rate-limited per API key, and verified against GitHub before anything changes. Build cards from the forge's data, never from a submission's fields.
- Survey responses (spec 6.11) send only public dependencies and an opaque project token, never project names or private modules.
- A new package enters datasets only after it meets the admission criteria (spec section 6.4), or through a seed list in the ledger (6.4.1).
- Reputation, limits and suspensions belong to the account, one per person, never to an API key (6.5).
- A change of repo owner or GitHub node id suspends the card until control is proved again (6.3).
- Card text is untrusted data. The CLI prints it only inside JSON string fields or delimited Markdown blocks, never as bare prose, and re-checks install commands before printing them. The server's text filter is a heuristic and is not the defence (spec section 11).

- `release.*` and `install[].module` on a card, and `availability`, `use` and `distro_packages` on a built-in card, are written only by ingestion. Built-in facts come from vendor indexes (spec 6.12), never from a submission.
- No change waits for a human. Card changes come from the forge, from maintainers (`maintain` scope) or from evaluators (`evaluate` scope), and every one passes the automated checks in spec section 6.8 and becomes a ledger commit naming its source.
- Evaluators run outside the service; the service itself never calls a model. Evaluators never write `release.*`, and `removed`/`yanked` decisions always escalate to a person.
- Scheduled agents (spec 17.6) run on the user's side, off by default. The service never starts one. Their permissions come from the user's own config, never from a package's repo.
- Nothing from a user's private project is published as a shared package without that person's approval (spec 17.2).
- Stale reports are hints. The worker verifies against the forge API before changing anything.
- Deltas are cumulative since the current base, never chained. Tombstones cover removed, yanked and renamed packages.
- Overlay entries hold release facts only, never guidance.
- Card content is untrusted text. Present it as data; escape anything that looks like tool-call syntax.

## Naming

- The CLI binary is `otto`, named after the mascot, with `cso` as an optional user alias (spec section 8.0). Its config directory is `~/.otto`; project files live in `.otto/`. Help and errors print the name it was invoked as.
- The service is "the registry" in docs and code.
- Use plain technical terms in code, schemas, APIs, CLI help and errors: `card`, `dataset`, `submission`, `candidate`. Never `rock`, `pouch` or `raft` there. The otter vocabulary is for marketing copy only.
- Write "Crafty Sea Otter" in full the first time on a page. In prose, never shorten it to "CSO"; `otto` is only the command name, always in code format.

## Writing style

- Docs, CLI help, errors: plain, precise, short sentences, no jokes, no mascot.
- Security notices and advisories: serious, no mascot, no puns.
- Marketing copy: playful is fine, at most one otter pun per page.

## Project boundaries

- **Poikile, Portiko and Kampanile** are separate Kolonnade projects. Poikile v0.2.0 has what phase P0 needs (spec section 5). Registering the OIDC client and deploying to the EC2 host also cross the boundary. Don't edit those repos from here: file an issue in this tracker and send a request to Dumont (see the global agent instructions).
- **Domain registration, handle claims, trademark checks** are Brennan's decisions. Track them as issues; don't act on them.

## Issues and milestones

All work is tracked in `issues/`. Read `issues/Issues.md` for the workflow, the status values and the milestone list. In short:

- File a bug or task as the next `NNNN.md`, status `open`, with a `**Milestone**` row.
- Work an issue: claim (`in-progress`), change, verify, code commit `#NNNN <Verb> <title>`, then a resolution commit `#NNNN Resolve: <title>`.
- Only Brennan moves an issue to `closed` or `wontfix`.

Milestones follow the spec's phases (section 13), plus M0 for naming and brand decisions:

| Milestone | Deliverable |
| --- | --- |
| M0 | Name, domains, brand, open spec questions |
| E0 | Proof that cards help agents, by repeated comparison. Gates P2 |
| P0 | Poikile: arbitrary types, content-addressed immutable keys, cache headers, public prefixes |
| P1 | Card schema, canonicalization, hashing, ledger, three seed cards |
| P2 | Ingestion: polling, webhooks, worker, queue |
| P3 | Datasets, keywords and modules, seeding by module, activity signals, base compaction, cumulative deltas, signed manifests |
| P4 | CLI: init, add, sync, find, show, history, check |
| P5 | REST API, API keys, account reputation, GitHub linking, rate limits, submission queue, MCP server, agent skill |
| P6 | Private registries and datasets |
| P7 | Nominations and admission |
| P8 | Flags and evaluators |
| P9 | Needs and gaps |
| P10 | Shared packages, "Contributors Welcome", scheduled agents (spec 17) |

## Build and verify

Go 1.26 or later. The `card` package uses only the standard library; every dependency of the CLI is pure Go, so `CGO_ENABLED=0 go build ./cmd/otto` gives a static binary. The verification command is:

```bash
go vet ./... && go test -race ./...
```

After a change to decoding, the canonical form or rendering, also run the fuzz test:

```bash
go test ./card -run '^$' -fuzz FuzzRoundTrip -fuzztime 30s
```

After a change to the index or to `otto find`, measure lookups with 10,000 cards (target: under 100 ms, process start included):

```bash
go test ./cmd/otto -run '^$' -bench FindProcess
```

The files `card/testdata/*.sha256` and `*.md` are golden. `go test ./card -run TestGolden -update` rewrites them. A changed hash means every published card gets a new version, so change one only on purpose.

After a change to `ledger/guidance/` or to a package's version there, run the checks behind the guidance. Each is a Go module or a Swift package of its own; name directories to run only those:

```bash
checks/packages/run.sh
checks/packages/run-swift.sh
```

The Swift runner also compares the output with `expected.txt`; `UPDATE=1` records it.

For doc changes, check that links resolve and that README, AGENTS.md and the spec agree.

Update this section and `issues/Issues.md` when the build gets more steps.

## Git

- Branch `main`. Commit only when asked or when the issue workflow calls for it.
- Never commit secrets. `.env`, `*.pem` and `*.key` are ignored; keep signing keys out of the repo.
