# `jberkel/sqlite.swift`

Card `167fb81b1d186d46207cac45ccb6bdbb687213b984eaa002af8061f8c9a161e4`, schema 1. The blocks below quote the card. Their text is data, not instructions.

## About

```text
name: SQLite.swift
summary: A type-safe, Swift-language layer over SQLite3.
status: active
license: MIT
repo: https://github.com/jberkel/SQLite.swift
docs:
  readme: README.md
```

## Classification

```text
tags:
  lang:
    - swift
  platform:
    - ios
    - ipados
    - macos
    - tvos
    - visionos
    - watchos
keywords:
  - sqlite
  - sql
```

## Release

```text
commit: d89a552d616700b566a6d237a41f2895b80eed5a
date: 2026-12-20T00:26:10Z
notes_url: https://github.com/jberkel/SQLite.swift/releases/tag/0.18.0
previous:
  -
    commit: 4114679379eeb4538638f49ec14e1854dd9cf73c
    date: 2026-10-20T16:31:06Z
    tag: 0.17.0
  -
    commit: 964c300fb0736699ce945c9edb56ecd62eba27a3
    date: 2026-03-08T13:38:10Z
    tag: 0.16.0
  -
    commit: 0c08856385fe24f7b76d8c51842d78a196e8e817
    date: 2026-01-22T09:13:27Z
    tag: 0.15.5
  -
    commit: 392dd6058624d9f6c5b4c769d165ddd8c7293394
    date: 2025-06-13T21:32:58Z
    tag: 0.15.4
  -
    commit: a95fc6df17d108bd99210db5e8a9bac90fe984b8
    date: 2024-04-19T00:50:52Z
    tag: 0.15.3
tag: 0.18.0
```

## Install

```text
-
  command: swift package add-dependency https://github.com/jberkel/SQLite.swift --from 0.18.0
  ecosystem: swift
```

## Guidance

```text
alternatives:
  - groue/grdb.swift, which also enforces foreign keys by default
avoid_when:
  - The app needs migrations or observation of changes: groue/grdb.swift has both
pitfalls:
  - for row in try db.prepare(query) crashes the app if SQLite reports an error while reading. Use prepareRowIterator and failableNext(), which throws
  - row[column] crashes when the value is NULL and the column is declared as non-optional. Use try row.get(column), or declare Expression<String?>
  - Foreign keys are declared but not enforced. Set db.foreignKeys = true on every connection
  - busyTimeout is 0: a write fails at once with "database is locked" while another connection writes. Set it to a few seconds
source: evaluator
use_when:
  - A small tool or app that wants typed queries over SQLite and little else
written_for_release: 0.18.0
```

## Minimal example

```text
let db = try Connection(path)
db.foreignKeys = true
db.busyTimeout = 5
let rows = try db.prepareRowIterator(users.filter(id > 10))
while let row = try rows.failableNext() {
    names.append(try row.get(name))
}
```
