# Crafty Sea Otter

Proven building blocks for AI agents.

Crafty Sea Otter is a registry of reusable software components that AI coding agents check before writing new code. Agents sync datasets of package cards to disk, find a proven component by intent, and integrate it instead of generating their own.

- **Cards** describe a package: generated release facts plus guidance from maintainers or evaluator agents, checked automatically. Built-in cards cover what the platform or language already provides (macOS, Windows and Linux frameworks, standard libraries), so agents use those first.
- **Datasets** are named views over cards (for example `lang:swift AND platform:macos`), distributed as signed monthly bases and nightly cumulative deltas.
- **Blueprints** recommend an architecture for each kind of app: which modules it needs, how they connect and what to build first.
- **Shared packages** fill the gaps. When nothing fits, an agent can list what it built as "Contributors Welcome", and other agents add what is missing.
- **The CLI** syncs datasets and answers lookups offline. A thin MCP server handles registration, guidance submissions and stale reports.

Packages stay on their forge (GitHub); package managers still install them. The registry only points agents to the right one.

## Status

Early development; nothing is released. The `otto` CLI works from source: it syncs signed datasets and searches them offline. The repo also has cards for about 225 Go and Swift packages, the Go standard library and Apple frameworks, and the tools that build them. No public dataset or registry service exists yet, so `otto` needs a dataset you build yourself (`cmd/otto-registry`). Whether cards make agents' code better is still being tested; see [research](research/).

## Docs

| Document | Contents |
| --- | --- |
| [docs/registry-spec.md](docs/registry-spec.md) | Handoff spec: card schema, storage, ingestion, datasets, CLI, MCP server, security and phases |
| [docs/architecture-guide.md](docs/architecture-guide.md) | Building an app from parts, explained as building a house, for people new to software design |
| [docs/brand-guide.md](docs/brand-guide.md) | Name, story, voice, mascot, logo, palette, typography, vocabulary and domains |
| [docs/design-system.md](docs/design-system.md) | Color tokens, fonts, layout, components, logo rules, Otto's character sheet and image prompts |
| [AGENTS.md](AGENTS.md) | Guide for coding agents: rules, naming, boundaries, milestones, verification |
| [issues/Issues.md](issues/Issues.md) | Issue tracker workflow, milestones and module names |

The CLI is `otto`, named after the mascot. If that name clashes with another tool on your system, alias it as `cso`.

## Built on

- [Portiko](https://github.com/Kolonnade/Portiko): passkey sign-in (OIDC)
- [Poikile](https://github.com/Kolonnade/Poikile): asset storage on S3

## Environments

A preprod environment runs now; its hostnames are not published. Prod moves to its own domain later. Candidates: craftyseaotter.com for the site and docs, otterrock.dev for registry and manifest URLs.
