# `mattn/go-sqlite3`

Card `9275b042da984464498cd3cfe44fe728508285c4e716e358d457d8cd686098dc`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: go-sqlite3
summary: sqlite3 driver for go using database/sql
status: active
license: MIT
repo: https://github.com/mattn/go-sqlite3
docs:
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - c
    - go
  platform:
    - linux
    - macos
    - windows
keywords:
  - sqlite
  - sql
```

## Release

```text
commit: b6d58bda59ecdf82b18cb99f23cdc8ddbf9e870f
date: 2026-12-13T16:11:48Z
notes_url: https://github.com/mattn/go-sqlite3/releases/tag/v1.14.55
previous:
  -
    commit: 72fe5dfa003a27896941c3ec23ccfee99773f0d6
    date: 2026-12-12T02:17:10Z
    tag: v1.14.54
  -
    commit: 93c7e0a2ec6762a38ab371755d49a2b3f4a12e67
    date: 2026-11-05T15:04:21Z
    tag: v1.14.53
  -
    commit: b0be46fa28d17ee0b65c79774ac0dad84b6db068
    date: 2026-09-05T04:18:57Z
    tag: v1.14.52
  -
    commit: d7f5da78b925a323d8c14579565d46a924c2cf52
    date: 2026-09-05T03:03:02Z
    tag: v1.14.51
  -
    commit: 58c8e145308ceded07d1df2ac1b65999499e7055
    date: 2026-08-17T09:24:51Z
    tag: v1.14.50
tag: v1.14.55
```

## Install

```text
-
  command: go get github.com/mattn/go-sqlite3@v1.14.55
  ecosystem: go
```

## Guidance

```text
avoid_when:
  - Building without cgo, as for static or cross-compiled binaries: with CGO_ENABLED=0 it builds and then fails when the database is opened. modernc.org/sqlite needs no cgo
pitfalls:
  - Foreign keys are off, and PRAGMA foreign_keys = ON through db.Exec reaches one pooled connection. Put settings in the DSN: file:app.db?_foreign_keys=1&_journal_mode=WAL&_txlock=immediate
  - Unknown DSN options are ignored without an error, among them _pragma=foreign_keys(1), which is the spelling of modernc.org/sqlite. Read a setting back at startup
  - A transaction that reads and then writes fails at once with database is locked when another writer got in between; the busy timeout does not help. Set _txlock=immediate
  - Each connection to :memory: is a separate empty database, so tables seem to vanish. Call SetMaxOpenConns(1), or use a file in tests
source: evaluator
written_for_release: v1.14.55
```
