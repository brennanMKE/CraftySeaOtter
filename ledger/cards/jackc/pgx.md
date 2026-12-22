# `jackc/pgx`

Card `1d4844ee230144987803abb185be02374f32e3e2906ac0abe474e1e80338aa19`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: pgx
summary: PostgreSQL driver and toolkit for Go
status: active
license: MIT
repo: https://github.com/jackc/pgx
docs:
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - go
  platform:
    - linux
    - macos
    - windows
keywords:
  - postgres
  - sql
```

## Release

```text
commit: 1e38d71d74e94fd3b35cbe5b3415109a870d5b91
date: 2026-11-11T18:26:18Z
previous:
  -
    commit: b2ef08bbb951384e3936e45de60de60609f2d2ba
    date: 2026-10-31T01:11:21Z
    tag: v5.12.0
  -
    commit: 5e583fa7aabfa88b796292f849fc9d7d75ac159d
    date: 2026-09-07T23:46:37Z
    tag: v5.11.0
  -
    commit: 7293fb11125be0373a92f716683f2d494f6fd4b0
    date: 2026-06-03T00:41:58Z
    tag: v5.10.0
  -
    commit: 0aeabbcf11d859229c1f0b20e710d3596c76bf27
    date: 2026-04-19T00:37:23Z
    tag: v5.9.2
  -
    commit: 4e4eaedb47b7b3cfba0a1b0a9e6a3f015764f046
    date: 2026-03-22T14:22:44Z
    tag: v5.9.1
tag: v5.13.0
```

## Install

```text
-
  command: go get github.com/jackc/pgx/v5@v5.13.0
  ecosystem: go
  module: github.com/jackc/pgx/v5
```

## Guidance

```text
alternatives:
  - sqlc-dev/sqlc generates typed Go code from SQL
pitfalls:
  - Without sslmode the client falls back to an unencrypted connection, password included, and sslmode=require does not check the certificate. Use sslmode=verify-full across a network
  - rows.Next() also returns false after an error halfway, so a loop without rows.Err() returns part of the result as if it were all. Check it, or use pgx.CollectRows
  - QueryRow and CollectOneRow drop extra rows without an error. Where a second row would be a bug, use pgx.CollectExactlyOneRow
  - Open Rows hold their connection. A query on the pool inside a rows.Next() loop takes a second one, and once MaxConns are in use everything waits with no error. Collect the rows first, and give queries a deadline. The default MaxConns is the larger of 4 and the CPU count
  - Queries are cached as named prepared statements on each connection. For a pooler that can't keep those per client, set default_query_exec_mode=exec
source: evaluator
use_when:
  - PostgreSQL from Go; for libraries that need database/sql, import pgx/v5/stdlib and open the driver pgx
written_for_release: v5.13.0
```
